#!/usr/bin/env bash
# Capture full root-only upgrade logs, publish only a bounded synthetic report.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 && $# == 1 ]]
IP="$1"
python3 -c 'import ipaddress,sys;ipaddress.IPv4Address(sys.argv[1])' "$IP"
install -d -o root -g root -m 0700 /var/log/aionet/diagnostics
exec 7>/run/lock/aionet-diagnostic-upgrade.lock
flock -n 7 || { echo "Diagnostic upgrade already running";exit 1; }
RUN=$(mktemp -d "/var/log/aionet/diagnostics/$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
export AIONET_DIAGNOSTIC_RUN="$RUN"
export AIONET_UPGRADE_LOG_WRAPPED=1
rc=0
set +e
bash scripts/upgrade_aionet.sh "$IP" 2>&1 | tee "$RUN/upgrade.log"
statuses=("${PIPESTATUS[@]}")
set -e
rc=${statuses[0]}
if ((statuses[1]!=0 && rc==0));then rc=1;fi
echo "$rc" > "$RUN/upgrade.exit"
# Read-only probes even after failed upgrade. Report identifies actual running binary.
audit=0
python3 scripts/relevance_audit.py --out "$RUN/serp" --probe-limit 15 > "$RUN/serp.log" 2>&1 || audit=$?
echo "$audit" > "$RUN/serp.exit"
python3 scripts/diagnostic_report.py "$RUN" > "$RUN/report.log" 2>&1 || { echo "Report generation failed: $RUN/report.log";exit 1; }
ln -sfn "$(basename "$RUN")" /var/log/aionet/diagnostics/latest
# Root-owned directory, no operator-writable paths or raw logs.
if [[ ! -L /var/lib/aionet-diagnostics ]] && install -d -o root -g oly-source-admin -m 0750 /var/lib/aionet-diagnostics;then
  export_file=$(mktemp /var/lib/aionet-diagnostics/.report.XXXXXXXX)
  if install -o root -g oly-source-admin -m 0640 "$RUN/report.json" "$export_file";then mv -fT "$export_file" /var/lib/aionet-diagnostics/report.json;else rm -f "$export_file";fi
fi
echo "Diagnostics: $RUN"
echo "Upgrade exit=$rc; live SERP audit exit=$audit"
# Separate branch, no code modifications, never publish private terminal output.
if bash scripts/publish_diagnostics.sh "$RUN/report.json" > "$RUN/publish.log" 2>&1;then
 echo "Diagnostic report published: GitHub branch aionet-diagnostics/report.json"
else
 echo "Diagnostic report saved locally; GitHub write authentication or network unavailable. See $RUN/publish.log"
fi
# Retain last 14 days of diagnostic runs, never delete the latest run.
find /var/log/aionet/diagnostics -mindepth 1 -maxdepth 1 -type d -name '20*T*-*' -mtime +14 -exec rm -rf -- {} +
if ((rc!=0));then exit "$rc";fi
exit "$audit"
