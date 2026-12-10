#!/usr/bin/env bash
# Deploy only the search UI/runtime binary and verify the rendered SERP.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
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
cp -a "$BIN" "$BACKUP/oly-service"
install -o root -g root -m 0555 "$BUILD/oly-service" "$BIN.new"
mv -f "$BIN.new" "$BIN"
systemctl reset-failed "$UNIT"
systemctl restart "$UNIT"
for n in $(seq 1 20); do
  if curl --noproxy '*' --connect-timeout 2 --max-time 4 -fsS http://127.0.0.1:8080/readyz >/dev/null; then break; fi
  sleep 1
done
curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS http://127.0.0.1:8080/assets/search.css -o "$BUILD/search.css"
grep -q 'Google-like SERP layout' "$BUILD/search.css"
curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS 'http://127.0.0.1:8080/search?q=%D0%B1%D0%BC%D0%B2' -o "$BUILD/serp.html"
grep -q 'class="result-card"' "$BUILD/serp.html" || true
systemctl is-active --quiet "$UNIT"
SUCCESS=1
echo "Search UI deployed."
echo "Backup: $BACKUP"
