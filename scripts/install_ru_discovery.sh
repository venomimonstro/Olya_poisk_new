#!/usr/bin/env bash
set -Eeuo pipefail
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat SYSTEMD_COLORS=0
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
cd "$(dirname "$0")/.."
# Require verified schema before enabling recurring work. No extra network.
runuser -u postgres -- psql -X -P pager=off -h /var/run/postgresql -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc "SELECT 1 WHERE to_regprocedure('crawl.collect_ru_discovery(integer)') IS NOT NULL" | grep -qx 1
install -o root -g root -m 0644 deploy/systemd/oly-discovery.service /etc/systemd/system/oly-discovery.service
install -o root -g root -m 0644 deploy/systemd/oly-discovery.timer /etc/systemd/system/oly-discovery.timer
systemctl daemon-reload
systemctl start oly-discovery.service
systemctl enable --now oly-discovery.timer
systemctl list-timers oly-discovery.timer --no-pager
runuser -u postgres -- psql -X -P pager=off -h /var/run/postgresql -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/audit_ru_discovery.sql
