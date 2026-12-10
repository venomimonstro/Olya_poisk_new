#!/usr/bin/env bash
# Targeted repair, without database migrations.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root"; exit 1; }
ip=$1
shift
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
build=$(mktemp -d)
backup="/root/aionet-crawl-repair-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$backup"
changed=0
complete=0
catalog=0
if systemctl is-active --quiet oly-catalog.timer; then catalog=1; fi
restore(){
 rc=$?
 trap - EXIT
 if [[ $changed == 1 && $complete == 0 ]]; then
   set +e
   echo "Activation failed; restoring previous binaries."
   systemctl stop oly-source-admin oly-search oly-worker oly-crawl
   for name in oly-source oly-service; do
     install -o root -g root -m 0555 "$backup/$name" "/opt/oly/bin/$name.restore"
     mv -f "/opt/oly/bin/$name.restore" "/opt/oly/bin/$name"
   done
   systemctl start oly-worker oly-crawl oly-search oly-source-admin
   if [[ $catalog == 1 ]]; then systemctl start oly-catalog.timer; fi
 fi
 rm -rf "$build"
 exit "$rc"
}
trap restore EXIT
go test -count=1 -tags olyzstd ./internal/sourceadmin ./internal/frontier ./internal/crawlrun ./internal/servicerun ./internal/search ./internal/websearch
for name in oly-source oly-service; do
 go build -trimpath -tags olyzstd -o "$build/$name" "./cmd/$name"
 cp -a "/opt/oly/bin/$name" "$backup/"
done
changed=1
if [[ $catalog == 1 ]]; then systemctl stop oly-catalog.timer oly-catalog.service; fi
systemctl stop oly-source-admin oly-search oly-worker oly-crawl
for name in oly-source oly-service; do
 install -o root -g root -m 0555 "$build/$name" "/opt/oly/bin/$name.new"
 mv -f "/opt/oly/bin/$name.new" "/opt/oly/bin/$name"
done
systemctl start oly-worker oly-crawl oly-search oly-source-admin
if [[ $catalog == 1 ]]; then systemctl start oly-catalog.timer; fi
systemctl is-active oly-worker oly-crawl oly-search oly-source-admin
python3 scripts/check_crawl_preview.py "$ip"
complete=1
echo "Repair installed. Backup: $backup"
if [[ $# -gt 0 ]]; then python3 scripts/check_crawl_preview.py "$ip" "$@"; fi
