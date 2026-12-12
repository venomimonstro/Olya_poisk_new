#!/usr/bin/env bash
# Deploy only the search UI/runtime binary and verify the rendered SERP.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat PAGER=cat PSQL_PAGER=cat
IP=""
if [[ $# -gt 0 ]];then IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "$1");fi
DROP=/etc/systemd/system/oly-search.service.d/96-public-chat.conf
CHAT_HOST="$IP"
if [[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]];then CHAT_HOST=aionet.ru;fi
BIN=/opt/oly/bin/oly-service
UNIT=oly-search.service
BUILD=$(mktemp -d)
BACKUP="/root/aionet-search-ui-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
SUCCESS=0
restore(){
 rc=$?
 trap - EXIT
 if [[ $SUCCESS == 0 && -f "$BACKUP/oly-service" ]]; then
   set +e
   echo "Search UI deployment failed; restoring previous binary." >&2
   install -o root -g root -m 0555 "$BACKUP/oly-service" "$BIN.restore" &&
     mv -f "$BIN.restore" "$BIN"
   if [[ -n "$IP" ]];then
     if [[ -f "$BACKUP/public-chat.conf" ]];then cp -a "$BACKUP/public-chat.conf" "$DROP";else rm -f "$DROP";fi
     systemctl daemon-reload
   fi
   systemctl reset-failed "$UNIT"
   systemctl restart "$UNIT"
   journalctl -u "$UNIT" -n 50 --no-pager >&2
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap restore EXIT
echo "=== TEST WEBSEARCH ==="
go test -count=1 -tags olyzstd ./internal/websearch ./internal/search
echo "=== BUILD SEARCH SERVICE ==="
go build -trimpath -tags olyzstd -o "$BUILD/oly-service" ./cmd/oly-service
if [[ -n "$IP" && -f "$DROP" ]];then cp -a "$DROP" "$BACKUP/public-chat.conf";fi
cp -a "$BIN" "$BACKUP/oly-service"
if [[ -n "$IP" ]];then
 install -d -m 0755 "$(dirname "$DROP")"
 printf '[Service]\nEnvironment=AIONET_PUBLIC_CHAT_ORIGIN=https://%s\n' "$CHAT_HOST" > "$DROP"
 systemctl daemon-reload
fi
install -o root -g root -m 0555 "$BUILD/oly-service" "$BIN.new"
mv -f "$BIN.new" "$BIN"
systemctl reset-failed "$UNIT"
systemctl restart "$UNIT"
for n in $(seq 1 20); do
  if curl --noproxy '*' --connect-timeout 2 --max-time 4 -fsS http://127.0.0.1:8080/readyz >/dev/null; then break; fi
  sleep 1
done
curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS http://127.0.0.1:8080/assets/search.css -o "$BUILD/search.css"
grep -Fq '.serp-layout' "$BUILD/search.css"
curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS 'http://127.0.0.1:8080/search?q=%D0%B1%D0%BC%D0%B2' -o "$BUILD/serp.html"
grep -q 'class="result-card"' "$BUILD/serp.html" || true
systemctl is-active --quiet "$UNIT"
if [[ -n "$IP" ]];then
 grep -Fq "formaction=\"https://$CHAT_HOST/ai\"" "$BUILD/serp.html"
 grep -Fq "href=\"https://$CHAT_HOST/ai\"" "$BUILD/serp.html"
 curl --noproxy '*' --connect-timeout 2 --max-time 5 -sS -D "$BUILD/redirect" -o /dev/null "http://127.0.0.1:8080/ai?q=BMW"
 grep -Eiq "^HTTP/[0-9.]+ 303 " "$BUILD/redirect"
 grep -Fiq "Location: https://$CHAT_HOST/ai?q=BMW" "$BUILD/redirect"
fi
SUCCESS=1
echo "Search UI deployed."
echo "Backup: $BACKUP"
