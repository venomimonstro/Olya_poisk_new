#!/usr/bin/env bash
# Upgrade only an already running workspace installation; no new public exposure.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
UNIT=oly-workspace.service
BIN=/opt/oly/bin/oly-workspace
systemctl is-active --quiet "$UNIT"
[[ -f "$BIN" && ! -L "$BIN" ]]
pid=$(systemctl show -p MainPID --value "$UNIT")
[[ "$pid" =~ ^[1-9][0-9]*$ ]]
cmp -s "/proc/$pid/exe" "$BIN"
build=$(mktemp -d)
changed=0
finish(){
 rc=$?
 trap - EXIT
 if [[ $rc != 0 && $changed == 1 ]]; then
  install -m 0555 "$build/previous" "$BIN.restore" && mv -f "$BIN.restore" "$BIN"
  systemctl restart "$UNIT" || true
 fi
 rm -rf "$build"
 exit "$rc"
}
trap finish EXIT
go build -trimpath -tags olyzstd -o "$build/oly-workspace" ./cmd/oly-workspace
cp -a "$BIN" "$build/previous"
changed=1
install -m 0555 "$build/oly-workspace" "$BIN.new"
mv -f "$BIN.new" "$BIN"
systemctl restart "$UNIT"
systemctl is-active --quiet "$UNIT"
pid=$(systemctl show -p MainPID --value "$UNIT")
[[ "$pid" =~ ^[1-9][0-9]*$ ]]
cmp -s "/proc/$pid/exe" "$build/oly-workspace"
echo "Workspace region settings binary running."
