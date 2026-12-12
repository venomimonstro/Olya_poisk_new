#!/usr/bin/env bash
# Explicit public domain activation. Preserve IP preview and private admin.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
export PAGER=cat SYSTEMD_PAGER=cat PSQL_PAGER=cat
exec 7>/run/lock/aionet-domain.lock
flock -n 7 || { echo 'Domain activation already running';exit 1; }
domain=aionet.ru
httpconf=/etc/nginx/conf.d/aionet-domain-http.conf
httpsconf=/etc/nginx/conf.d/aionet-domain-https.conf
chatdrop=/etc/systemd/system/oly-chat.service.d/97-public-domain.conf
searchdrop=/etc/systemd/system/oly-search.service.d/96-public-chat.conf
backup="/root/aionet-domain-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$backup"
python3 - "$IP" <<'PY'
import socket,sys
ip=sys.argv[1]
v4={v[4][0] for v in socket.getaddrinfo("aionet.ru",80,socket.AF_INET,socket.SOCK_STREAM)}
try:v6={v[4][0] for v in socket.getaddrinfo("aionet.ru",80,socket.AF_INET6,socket.SOCK_STREAM)}
except socket.gaierror as exc:
    if exc.errno not in (socket.EAI_NONAME,getattr(socket,"EAI_NODATA",socket.EAI_NONAME)):raise
    v6=set()
print("DNS A:",sorted(v4),"AAAA:",sorted(v6))
if v4!={ip} or v6:raise SystemExit("Set A @ to server IPv4 and remove AAAA unless IPv6 is configured; retry after DNS propagation.")
PY
if ! command -v certbot >/dev/null;then
 echo 'Install Certbot: apt-get update && apt-get install -y certbot';exit 1
fi
nginx -T > "$backup/nginx-before.txt" 2>&1
# Never shadow another application's domain or overwrite unknown files.
python3 - "$backup/nginx-before.txt" <<'PY'
import pathlib,re,sys
allowed={"/etc/nginx/conf.d/aionet-domain-http.conf","/etc/nginx/conf.d/aionet-domain-https.conf"}
current=""
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    if line.startswith("# configuration file "):current=line.removeprefix("# configuration file ").rstrip(":")
    m=re.match(r"\s*server_name\s+([^;]+);",line)
    if m and "aionet.ru" in m[1].split() and current not in allowed:
        raise SystemExit("Existing unmanaged aionet.ru vhost: "+current)
PY
for p in "$httpconf" "$httpsconf" "$chatdrop" "$searchdrop";do
 [[ ! -L "$p" ]] || { echo "Refusing symlink $p";exit 1; }
 if [[ -f "$p" ]];then cp -a "$p" "$backup/$(basename "$p")";fi
done
changed=0
success=0
services_changed=0
http_verified=0
probe_file=""
restore(){
 rc=$?
 trap - EXIT
 if [[ -n "$probe_file" ]];then rm -f -- "$probe_file";fi
 if ((changed && !success));then
  set +e
  for p in "$httpconf" "$httpsconf" "$chatdrop" "$searchdrop";do
   if [[ "$p" == "$httpconf" && "$http_verified" == 1 && ! -f "$backup/$(basename "$p")" ]];then
    install -m 0644 "$backup/domain-http.bootstrap" "$httpconf"
    continue
   fi
   if [[ -f "$backup/$(basename "$p")" ]];then cp -a "$backup/$(basename "$p")" "$p";else rm -f "$p";fi
  done
  if ((services_changed));then
   systemctl daemon-reload
   systemctl restart oly-chat.service oly-search.service
  fi
  nginx -t && systemctl reload nginx
  echo "Domain HTTPS activation rolled back; backup: $backup" >&2
  if ((http_verified));then echo "ACME HTTP route was verified; a new HTTP bootstrap is retained only when no prior vhost existed." >&2;fi
 fi
 exit "$rc"
}
trap restore EXIT
# Install only the HTTP challenge host first. No service is stopped for ACME.
changed=1
# Set explicit traversal permissions on every dedicated ACME directory.
# Do not chmod unrelated webroots or any private key directory.
for dir in /var/www/aionet-acme /var/www/aionet-acme/.well-known /var/www/aionet-acme/.well-known/acme-challenge;do
 [[ ! -L "$dir" ]] || { echo "Refusing ACME symlink: $dir";exit 1; }
 install -d -o root -g root -m 0755 "$dir"
 chmod 0755 "$dir"
done
python3 scripts/render_aionet_domain_vhosts.py "$IP" "$backup/nginx-before.txt" "$backup"
# Until domain TLS is verified, send non-ACME traffic to the existing
# encrypted IP preview (no cleartext chat or credential submission).
sed "s|return 308 https://aionet.ru|return 302 https://$IP|" "$backup/domain-http.generated" > "$backup/domain-http.bootstrap"
install -m 0644 "$backup/domain-http.bootstrap" "$httpconf"
nginx -T > "$backup/nginx-with-domain.txt" 2>&1
grep -Fxq "# configuration file $httpconf:" "$backup/nginx-with-domain.txt" || { echo 'Nginx does not include the new domain configuration';exit 1; }
if grep -Ei 'conflicting server name "aionet[.]ru"' "$backup/nginx-with-domain.txt";then echo 'Duplicate domain vhost; refusing ambiguous activation';exit 1;fi
systemctl reload nginx
# Verify a random, real file over the identical HTTP-01 route BEFORE contacting CA.
probe_file=$(mktemp /var/www/aionet-acme/.well-known/acme-challenge/aionet-preflight-XXXXXXXXXXXX)
openssl rand -hex 32 > "$probe_file"
chmod 0644 "$probe_file"
probe_path="/.well-known/acme-challenge/$(basename "$probe_file")"
verify_acme(){
 local address=$1 code
 code=$(curl --noproxy '*' --resolve "aionet.ru:80:$address" --connect-timeout 3 --max-time 8 -sS -o "$backup/acme-response" -w '%{http_code}' "http://aionet.ru$probe_path") || return 1
 if [[ "$code" != 200 ]] || ! cmp -s "$probe_file" "$backup/acme-response";then
  echo "ACME preflight $address: HTTP $code or wrong body" >&2;return 1
 fi
 echo "ACME preflight $address: HTTP 200, exact token verified"
}
ready_http=0
for n in $(seq 1 5);do
 if verify_acme 127.0.0.1 && verify_acme "$IP";then ready_http=1;break;fi
 sleep 1
done
if [[ "$ready_http" != 1 ]];then
 echo 'ACME preflight failed; certificate request not sent. Inspect active port 80 listeners and Nginx errors:' >&2
 ss -ltnp 'sport = :80' >&2 || true
 namei -l "$probe_file" >&2 || true
 journalctl -u nginx.service -n 20 --no-pager >&2 || true
 exit 1
fi
http_verified=1
rm -f -- "$probe_file";probe_file=""
# Certbot reuses the named certificate when valid; no forced renewal.
# Public challenge files must be readable; Certbot protects private keys itself.
(umask 022; certbot certonly --webroot -w /var/www/aionet-acme --cert-name aionet.ru -d aionet.ru \
 --non-interactive --agree-tos --register-unsafely-without-email --keep-until-expiring)
openssl x509 -in /etc/letsencrypt/live/aionet.ru/fullchain.pem -noout -checkhost aionet.ru
openssl x509 -in /etc/letsencrypt/live/aionet.ru/fullchain.pem -noout -checkend 86400
install -d -m 0755 "$(dirname "$chatdrop")" "$(dirname "$searchdrop")"
services_changed=1
printf '[Service]\nEnvironment=AIONET_PUBLIC_DOMAIN=https://aionet.ru\n' > "$chatdrop"
systemctl daemon-reload
bash scripts/repair_ai_admin.sh "$IP"
# This changes only public navigation; existing IP admin remains unchanged.
printf '[Service]\nEnvironment=AIONET_PUBLIC_CHAT_ORIGIN=https://aionet.ru\n' > "$searchdrop"
systemctl daemon-reload
systemctl restart oly-search.service
install -m 0644 "$backup/domain-https.generated" "$httpsconf"
nginx -t
systemctl reload nginx
ready=0
for n in $(seq 1 15);do
 if curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --connect-timeout 3 --max-time 10 -fsS https://aionet.ru/ -o "$backup/home.html" &&
 grep -Fq 'formaction="https://aionet.ru/ai"' "$backup/home.html" &&
 curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --connect-timeout 3 --max-time 10 -fsS 'https://aionet.ru/ai?q=BMW' -o "$backup/chat.html" &&
 grep -q 'name="consent"' "$backup/chat.html";then ready=1;break;fi
 sleep 1
done
[[ $ready == 1 ]] || { echo 'Domain search/chat readiness failed';exit 1; }
code=$(curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --max-time 10 -sS -o /dev/null -w '%{http_code}' https://aionet.ru/ai-admin)
[[ "$code" == 403 || "$code" == 404 ]]
python3 scripts/check_olya_ai_dialog.py aionet.ru
install -m 0644 "$backup/domain-http.generated" "$httpconf"
nginx -t
systemctl reload nginx
code=$(curl --noproxy '*' --resolve "aionet.ru:80:$IP" --max-time 10 -sS -o /dev/null -w '%{http_code} %{redirect_url}' http://aionet.ru/)
[[ "$code" == "308 https://aionet.ru/" ]]
install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
printf '#!/bin/sh\nnginx -t && systemctl reload nginx\n' > /etc/letsencrypt/renewal-hooks/deploy/aionet-reload-nginx
chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/aionet-reload-nginx
if [[ $(systemctl show -p LoadState --value certbot.timer) == loaded ]];then
 systemctl enable --now certbot.timer
else
 echo 'Verify Certbot automatic renewal mechanism (timer or cron).'
fi
success=1
echo "Domain ready: https://aionet.ru/ and https://aionet.ru/ai"
echo "Private admin remains https://$IP:8443/ai-admin; backup: $backup"
