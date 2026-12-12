#!/usr/bin/env bash
# Run independent acceptance stages without losing a healthy core on edge failure.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
if [[ "${AIONET_UPGRADE_LOG_WRAPPED:-0}" != 1 ]];then exec bash scripts/upgrade_with_diagnostics.sh "$@";fi
if [[ $# != 1 ]];then echo "Usage: bash scripts/upgrade_aionet.sh 45.144.177.99" >&2;exit 2;fi
if ! IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "$1" 2>/dev/null);then
 echo "Specify actual server IPv4, e.g. bash scripts/upgrade_aionet.sh 45.144.177.99" >&2;exit 2
fi
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat
exec 6>/run/lock/aionet-comprehensive-upgrade.lock
flock -n 6 || { echo 'Comprehensive upgrade already running';exit 1; }
rc=0
if bash scripts/upgrade_admin_quality.sh "$IP";then
 echo 'CORE + ROUTES: PASS'
else
 echo 'Core/route upgrade reported failure; verify actual installed revision before proceeding.'
 rc=1
fi
HEAD=$(git rev-parse HEAD)
for unit in oly-source-admin oly-search oly-worker oly-crawl;do
 systemctl is-active --quiet "$unit.service" || { echo "STOP: $unit unavailable";exit 1; }
 pid=$(systemctl show -p MainPID --value "$unit.service")
 [[ "$pid" =~ ^[1-9][0-9]*$ ]]
 binary=oly-service
 if [[ "$unit" == oly-source-admin ]];then binary=oly-source;fi
 go version -m "/opt/oly/bin/$binary" | grep -Fq "vcs.revision=$HEAD"
 cmp -s "/proc/$pid/exe" "/opt/oly/bin/$binary" || { echo "STOP: $unit running old executable";exit 1; }
done
curl --noproxy '*' --connect-timeout 2 --max-time 8 -fsS http://127.0.0.1:8080/readyz >/dev/null
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/check_classifiers.sql
echo '=== INDEPENDENT PUBLIC COVERAGE ==='
install -m 0644 deploy/systemd/oly-index-coverage.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now oly-index-coverage.timer || rc=1
systemctl start oly-index-coverage.service || rc=1
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/check_index_funnel.sql || rc=1
python3 scripts/check_index_funnel_ui.py "$IP" || rc=1
echo '=== PROJECT ANALYTICS AND KEYSTAT ==='
if bash scripts/install_project_analytics.sh "$IP";then echo 'PROJECT: PASS';else rc=1;fi
echo '=== AIONET MAPS ==='
install -m 0644 deploy/systemd/oly-maps-import.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now oly-maps-import.timer || rc=1
if [[ -n "${AIONET_DIAGNOSTIC_RUN:-}" ]];then
 bash scripts/check_maps.sh "$IP" > "$AIONET_DIAGNOSTIC_RUN/maps.log" 2>&1 || rc=1
 cat "$AIONET_DIAGNOSTIC_RUN/maps.log"
else bash scripts/check_maps.sh "$IP" || rc=1;fi
echo '=== CRAWLER MAXIMUM PROFILE ==='
if bash scripts/enable_crawl_performance.sh --max;then echo 'PERFORMANCE: PASS';else rc=1;fi
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/free_discovery_headroom.sql || rc=1
if bash scripts/enable_ru_autoprobe.sh;then echo 'DISCOVERY: PASS';else rc=1;fi
echo '=== R30 DISCOVERY CAPACITY AND ADMISSION ==='
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/audit_discovery_growth.sql || rc=1
echo '=== PRIVATE SMTP CONTROL ==='
if bash scripts/install_mail_control.sh;then echo 'MAIL CONTROL: PASS';else echo 'MAIL CONTROL: FAIL';rc=1;fi
if [[ -f /etc/oly/identity.json ]];then
 bash scripts/install_aionet_id.sh --configured || rc=1
else
 echo "IDENTITY: configure SMTP at https://$IP:8443/mail-settings (search remains available)."
fi
echo '=== INDEPENDENT CRAWLER AND INDEX AUDIT ==='
bash scripts/audit_crawl_pipeline.sh || rc=1
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/audit_commoncrawl_ru.sql || rc=1
if [[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]];then
 bash scripts/check_aionet_domain.sh "$IP" || rc=1
else
 echo 'No managed domain HTTPS vhost. Run connect_aionet_domain.sh separately; no new CA request was made.'
fi
echo "COMPREHENSIVE STATUS: $rc (0=all executed checks passed; 1=inspect failed stage)"
exit "$rc"
