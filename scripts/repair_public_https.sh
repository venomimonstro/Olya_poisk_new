#!/usr/bin/env bash
# Restore only the public IP preview when there is no configured 443 listener.
# Never modify the private admin vhost or expose its paths on the public port.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
CERT=/etc/oly/tls/ip-preview.crt
CONF=/etc/nginx/conf.d/aionet-public-recovery.conf
BUILD=$(mktemp -d)
changed=0
finish(){
 rc=$?
 trap - EXIT
 if [[ $rc != 0 && $changed == 1 ]]; then
  rm -f "$CONF"
  nginx -t && systemctl reload nginx || true
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap finish EXIT
verify(){
 curl --noproxy '*' --connect-timeout 2 --max-time 8 -fsS --cacert "$CERT" --resolve "$IP:443:127.0.0.1" "https://$IP/search?q=BMW" -o "$BUILD/serp.html" &&
 grep -q '<title>' "$BUILD/serp.html" &&
 curl --noproxy '*' --connect-timeout 2 --max-time 8 -fsS --cacert "$CERT" --resolve "$IP:443:127.0.0.1" "https://$IP/search?type=products&q=BMW" -o "$BUILD/products.html" &&
 grep -q 'name="type" value="products"' "$BUILD/products.html"
}
if verify 2>/dev/null; then echo "Public HTTPS search already verified."; exit 0; fi
openssl x509 -in "$CERT" -noout -checkip "$IP"
python3 scripts/check_search_ui.py
nginx -T > "$BUILD/nginx-effective.conf" 2>"$BUILD/nginx-test.log" || { cat "$BUILD/nginx-test.log" >&2; exit 1; }
if [[ -e "$CONF" || -L "$CONF" ]] || [[ -n $(ss -H -ltn 'sport = :443') ]] || grep -Eq '^[[:space:]]*listen[[:space:]]+([^[:space:];]+:)?443([[:space:];]|$)' "$BUILD/nginx-effective.conf"; then
 echo "Existing port 443 configuration or listener detected; refusing to overwrite it." >&2
 exit 1
fi
BACKUP="/root/aionet-public-nginx-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
cp "$BUILD/nginx-effective.conf" "$BACKUP/nginx-effective.conf"
sed "s/@IP@/$IP/g" deploy/nginx/public-ip-recovery.conf > "$BUILD/public.conf"
changed=1
install -m 0644 "$BUILD/public.conf" "$CONF"
nginx -t
systemctl reload nginx
for n in $(seq 1 10); do
 if verify 2>/dev/null; then
  echo "Public HTTPS search and products verified on local port 443. Backup: $BACKUP"
  exit 0
 fi
 sleep 1
done
echo "Public HTTPS verification failed; removing recovery vhost." >&2
exit 1
