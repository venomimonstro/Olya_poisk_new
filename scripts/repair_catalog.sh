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
echo "=== RUN CATALOG STEPS ==="
BEFORE=$(runuser -u postgres -- psql -X -p 55432 -d aionet -Atqc "SELECT count(*) FROM crawl.origins;" || echo 0)
for n in 1 2 3 4 5; do
  systemctl start oly-catalog.service
  sleep 3
  AFTER=$(runuser -u postgres -- psql -X -p 55432 -d aionet -Atqc "SELECT count(*) FROM crawl.origins;" || echo 0)
  STATE=$(python3 - <<'PY'
import json
try:
    j=json.load(open('/var/lib/oly-catalog/job.json'))
    print(j.get('State',''))
except Exception:
    print('')
PY
)
  echo "step=$n sources=$AFTER state=$STATE"
  if [[ "$AFTER" =~ ^[0-9]+$ && "$BEFORE" =~ ^[0-9]+$ && "$AFTER" -gt "$BEFORE" ]]; then break; fi
  if [[ "$STATE" == "done" || "$STATE" == "error" ]]; then break; fi
done
echo "=== JOB ==="
cat /var/lib/oly-catalog/job.json || true
echo
echo "=== SOURCE COUNT ==="
FINAL=$(runuser -u postgres -- psql -X -p 55432 -d aionet -Atqc "SELECT count(*) FROM crawl.origins;" || echo 0)
echo "$FINAL"
echo "=== LAST CATALOG LOG ==="
journalctl -u oly-catalog.service -n 40 --no-pager
read -r JOB_STATE JOB_FOUND JOB_PROVIDER JOB_MESSAGE < <(python3 - <<'PY'
import json
try:
    j=json.load(open('/var/lib/oly-catalog/job.json'))
    msg=str(j.get('Message','')).replace('\n',' ').replace('\t',' ')
    print(j.get('State',''),j.get('Found',0),j.get('Provider',''),msg)
except Exception:
    print('missing 0 unknown missing-job')
PY
)
if [[ "$JOB_STATE" == "queued" && "$JOB_FOUND" == "0" && "$FINAL" =~ ^[0-9]+$ && "$BEFORE" =~ ^[0-9]+$ && "$FINAL" -le "$BEFORE" ]]; then
  echo "Catalog is still queued with zero imported sources. provider=$JOB_PROVIDER message=$JOB_MESSAGE" >&2
  exit 1
fi
SUCCESS=1
echo "Catalog importer deployed from $HEAD; sources before=$BEFORE after=$FINAL provider=$JOB_PROVIDER found=$JOB_FOUND"
echo "Backup: $BACKUP"
