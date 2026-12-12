#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
# Root bridge must never execute an admin-writable checkout. Stage an immutable
# snapshot of only the fixed scripts, configs and already-tested identity binary.
export GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS=-mod=readonly
go test -count=1 ./internal/identity ./internal/sourceadmin ./internal/runtimecfg
stage=$(mktemp -d /opt/oly/mail-control.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT
install -d -m 0700 "$stage/scripts" "$stage/deploy/db" "$stage/deploy/systemd" "$stage/deploy/nginx" "$stage/bin"
go build -trimpath -o "$stage/bin/oly-id" ./cmd/oly-id
for f in mail_control.py install_aionet_id.sh configure_aionet_id.py repair_public_ai_proxy.py;do install -m 0500 "scripts/$f" "$stage/scripts/$f";done
for f in identity_role.sql;do install -m 0400 "deploy/db/$f" "$stage/deploy/db/$f";done
install -m 0400 deploy/systemd/oly-id.service "$stage/deploy/systemd/"
install -m 0400 deploy/nginx/aionet-public-id-{zones,routes}.conf "$stage/deploy/nginx/"
python3 -m py_compile "$stage/scripts/"*.py
bash -n "$stage/scripts/install_aionet_id.sh"
# Refuse replacement while an operation runs; status is not interrupted otherwise.
if systemctl is-active --quiet oly-mail-control.service;then
 if [[ -e /run/lock/aionet-id-install.lock ]];then
  exec 9>/run/lock/aionet-id-install.lock
  flock -n 9 || { echo 'Identity operation active; retry upgrade later';exit 1; }
 fi
fi
systemctl stop oly-mail-control.socket oly-mail-control.service 2>/dev/null || true
if [[ -e /opt/oly/mail-control ]];then
 [[ -d /opt/oly/mail-control && ! -L /opt/oly/mail-control ]]
 mv /opt/oly/mail-control "/opt/oly/mail-control.previous-$(date +%s)-$$"
fi
mv "$stage" /opt/oly/mail-control
install -m 0644 deploy/systemd/oly-mail-control.{socket,service} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now oly-mail-control.socket
systemctl is-active --quiet oly-mail-control.socket
runuser -u oly-source-admin -- python3 - <<'PY'
import socket,json
with socket.socket(socket.AF_UNIX) as s:
 s.settimeout(8);s.connect("/run/aionet-mail/control.sock");s.sendall(b'{"action":"status"}\n')
 r=json.loads(s.makefile("rb").readline(8193))
 assert "configured" in r and "active" in r and "password" not in r
 print("Private mail control socket verified.")
PY
