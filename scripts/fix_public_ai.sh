#!/usr/bin/env bash
# No database migrations, no crawler restart, no provider requests.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "${1:?server IPv4 required}")
CERT=/etc/oly/tls/ip-preview.crt
BUILD=$(mktemp -d)
BACKUP="/root/aionet-public-ai-backup-$(date +%Y%m%d-%H%M%S)-$$"
CONF=""
changed=0
finish(){
 rc=$?
 trap - EXIT
 if [[ $rc != 0 && $changed == 1 ]]; then
  cp -a "$BACKUP/original.conf" "$CONF"
  nginx -t && systemctl reload nginx || true
  echo "Public AI route repair rolled back: $BACKUP" >&2
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap finish EXIT
openssl x509 -in "$CERT" -noout -checkip "$IP"
systemctl is-active --quiet oly-chat.service || { echo "oly-chat.service not active"; exit 1; }
# Probe actual public handler locally, before touching the proxy.
curl --noproxy '*' --connect-timeout 2 --max-time 10 -fsS -H "Host: $IP" -H 'X-Aionet-Client-IP: 127.0.0.1' "http://127.0.0.1:8092/ai?q=BMW&region=" -o "$BUILD/local.html"
grep -q 'Оля AI' "$BUILD/local.html"
if grep -qi 'polza' "$BUILD/local.html";then echo 'Unexpected provider branding in public chat' >&2;exit 1;fi
verify(){
 local base="https://$IP" path
 for path in '/ai' '/ai?q=BMW&region=' '/ai?q=&region=' '/ai/?q=BMW' '/ai?id=00000000000000000000000000000000' '/ai/chat.js' '/ai/style.css' '/search?q=BMW'; do
  curl --noproxy '*' --connect-timeout 2 --max-time 12 --cacert "$CERT" --resolve "$IP:443:127.0.0.1" -fsSL --max-redirs 2 "$base$path" -o "$BUILD/response" || return 1
  case "$path" in
    /ai|/ai\?*|/ai/\?*) grep -q 'Оля AI' "$BUILD/response" && grep -q 'name="consent"' "$BUILD/response" || return 1 ;;
    /search\?*)  { grep -Fq 'formaction="/ai"' "$BUILD/response" || grep -Fq "formaction=\"https://$IP/ai\"" "$BUILD/response" || { [[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]] && grep -Fq 'formaction="https://aionet.ru/ai"' "$BUILD/response"; }; } || return 1 ;;
    /ai/chat.js|/ai/style.css) [[ -s "$BUILD/response" ]] && ! grep -qi '<!doctype html' "$BUILD/response" || return 1 ;;
  esac
  if [[ "$path" == '/ai?q=BMW&region=' ]];then
   grep -Eq '<textarea[^>]*name="q"[^>]*>BMW</textarea>' "$BUILD/response" || return 1
  fi
  if [[ "$path" == '/ai?q=&region=' ]];then
   ! grep -q 'Не удалось прочитать параметры перехода' "$BUILD/response" || return 1
  fi
  echo "HTTPS $path OK"
 done
 local code
 code=$(curl --noproxy '*' --connect-timeout 2 --max-time 8 --cacert "$CERT" --resolve "$IP:443:127.0.0.1" -sS -o /dev/null -w '%{http_code}' "$base/ai-admin") || return 1
 [[ $code == 403 || $code == 404 ]] || { echo "Unexpected public admin status: $code" >&2; return 1; }
}
verify_address(){
 if curl --noproxy '*' --connect-timeout 2 --max-time 8 --cacert "$CERT" --resolve "$IP:443:$IP" -fsS "https://$IP/ai?q=BMW&region=" -o "$BUILD/address.html" && grep -q 'name="consent"' "$BUILD/address.html";then
  echo "Public IP address from VPS: AI verified"
 else
  echo "Public IP from VPS not verified; loopback TLS passed. Check browser address/firewall/NAT separately." >&2
 fi
}
if [[ "${2:-}" != "--refresh" ]] && verify; then echo "Public AI already verified."; verify_address; exit 0; fi
CONF=$(python3 scripts/repair_public_ai_proxy.py "$IP" "$BUILD/patched.conf" /etc/nginx/conf.d/aionet-ip.conf /etc/nginx/conf.d/aionet-public-recovery.conf)
mkdir -m 700 "$BACKUP"
cp -a "$CONF" "$BACKUP/original.conf"
changed=1
install -m 0644 "$BUILD/patched.conf" "$CONF"
nginx -t
systemctl reload nginx
sleep 3
verify
changed=0
verify_address
echo "Public AI repaired: https://$IP/ai · Backup: $BACKUP"
