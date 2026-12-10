#!/usr/bin/env bash
# Deploy only the LiveInternet catalog importer and print proof of the deployed revision.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
HEAD=$(git rev-parse HEAD)
echo "DEPLOY_COMMIT=$HEAD"
echo "DEPLOY_SUBJECT=$(git log -1 --pretty=%s)"
BIN=/opt/oly/bin/oly-source
BUILD=$(mktemp -d)
BACKUP="/root/aionet-catalog-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
SUCCESS=0
restore(){
 rc=$?
 trap - EXIT
 if [[ $SUCCESS == 0 && -f "$BACKUP/oly-source" ]]; then
   set +e
   echo "Catalog deploy failed; restoring previous oly-source." >&2
   install -o root -g root -m 0555 "$BACKUP/oly-source" "$BIN.restore" &&
     mv -f "$BIN.restore" "$BIN"
   systemctl reset-failed oly-source-admin.service oly-catalog.service
   systemctl restart oly-source-admin.service
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap restore EXIT
echo "=== TEST CATALOG ==="
go test -count=1 -tags olyzstd ./internal/sourceadmin ./internal/crawlpolicy ./internal/runtimecfg
echo "=== BUILD CATALOG ==="
go build -trimpath -tags olyzstd -o "$BUILD/oly-source" ./cmd/oly-source
cp -a "$BIN" "$BACKUP/oly-source"
install -o root -g root -m 0555 "$BUILD/oly-source" "$BIN.new"
mv -f "$BIN.new" "$BIN"
install -m 0644 deploy/systemd/oly-catalog.service /etc/systemd/system/oly-catalog.service
install -m 0644 deploy/systemd/oly-catalog.timer /etc/systemd/system/oly-catalog.timer
systemctl daemon-reload
systemctl reset-failed oly-catalog.service oly-catalog.timer oly-source-admin.service
systemctl restart oly-source-admin.service
systemctl enable --now oly-catalog.timer
echo "=== VERIFY DEPLOYMENT ==="
systemctl is-active --quiet oly-source-admin.service
systemctl is-active --quiet oly-catalog.timer
# Keep the new binary installed even when the external site rejects requests.
SUCCESS=1
systemctl start oly-catalog.service
echo "=== JOB STATE ==="
python3 - <<'PY'
import json,pathlib
p=pathlib.Path('/var/lib/oly-catalog/job.json')
if p.exists():
    j=json.loads(p.read_text())
    for k in ('State','Provider','Page','Found','Added','Existing','RetryAt','Message'):
        print(f"{k}: {j.get(k)}")
else:
    print('No catalog job')
PY
echo "=== DATABASE ==="
runuser -u postgres -- psql -X -p 55432 -d aionet -c "SELECT count(*) AS sources FROM crawl.origins;"
echo "=== CATALOG JOURNAL ==="
journalctl -u oly-catalog.service -n 20 --no-pager
echo "Catalog code deployed from $HEAD. Import outcome is shown separately above."
echo "Backup: $BACKUP"
