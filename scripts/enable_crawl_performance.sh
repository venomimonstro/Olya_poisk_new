#!/usr/bin/env bash
# Explicit root-operated profile change. Existing permissions and counters are preserved.
set -Eeuo pipefail
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat SYSTEMD_COLORS=0
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
PSQL=(runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1)
go version -m /opt/oly/bin/oly-service | grep -F "vcs.revision=$(git rev-parse HEAD)"
"${PSQL[@]}" -f scripts/check_crawl_performance.sql
case "$#:$*" in
  "0:") PROFILE_ARGS=() ;;
  "1:--max") PROFILE_ARGS=(--max) ;;
  *) echo "Usage: enable_crawl_performance.sh [--max]" >&2;exit 2 ;;
esac
profile_result=$(python3 scripts/crawl_performance_profile.py select "${PROFILE_ARGS[@]}")
read -r DAILY RESERVE SPACING CRAWL FETCH <<< "$profile_result"
[[ "$DAILY" =~ ^[0-9]+$ && "$RESERVE" =~ ^[0-9]+$ && "$SPACING" =~ ^[0-9]+$ && "$CRAWL" =~ ^[0-9]+$ && "$FETCH" =~ ^[0-9]+$ ]]
read -r OLD_DAILY OLD_RESERVE OLD_SPACING < <("${PSQL[@]}" -At -F ' ' -c "SELECT daily_limit,discovery_reserve,request_interval_ms FROM crawl.http_budget WHERE singleton")
[[ "$OLD_DAILY" =~ ^[0-9]+$ && "$OLD_RESERVE" =~ ^[0-9]+$ && "$OLD_SPACING" =~ ^[0-9]+$ ]]
BACKUP="/root/aionet-crawl-performance-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
cp -a /etc/oly/crawl.json /etc/oly/fetch.json "$BACKUP/"
DROP=/etc/systemd/system/oly-crawl.service.d/95-performance.conf
if [[ -f "$DROP" ]];then cp -a "$DROP" "$BACKUP/performance.conf";fi
printf '%s %s %s\n' "$OLD_DAILY" "$OLD_RESERVE" "$OLD_SPACING" > "$BACKUP/budget.txt"
restore(){
 rc=$?
 trap - EXIT
 if [[ $rc != 0 ]];then
  set +e
  systemctl stop oly-crawl.service
  cp -a "$BACKUP/crawl.json" /etc/oly/crawl.json
  cp -a "$BACKUP/fetch.json" /etc/oly/fetch.json
  if [[ -f "$BACKUP/performance.conf" ]];then cp -a "$BACKUP/performance.conf" "$DROP";else rm -f "$DROP";fi
  "${PSQL[@]}" -c "UPDATE crawl.http_budget SET daily_limit=$OLD_DAILY,discovery_reserve=$OLD_RESERVE,request_interval_ms=$OLD_SPACING WHERE singleton"
  systemctl daemon-reload
  systemctl restart oly-fetch.service
  systemctl restart oly-crawl.service
  echo "Performance settings restored; backup=$BACKUP" >&2
 fi
 exit "$rc"
}
trap restore EXIT
echo "Profile: daily=$DAILY discovery=$RESERVE spacing_ms=$SPACING crawl=$CRAWL fetch=$FETCH"
echo "=== STOP CRAWL ==="
systemctl stop oly-crawl.service
python3 scripts/crawl_performance_profile.py apply "$CRAWL" "$FETCH"
install -d -m 0755 "$(dirname "$DROP")"
printf '[Service]\nEnvironment=AIONET_FRONTIER_CONFIRM=REVIEWED_A1_BASELINE_AND_FRONTIER_CANARY\n' > "$DROP"
"${PSQL[@]}" -c "UPDATE crawl.http_budget SET daily_limit=$DAILY,discovery_reserve=$RESERVE,request_interval_ms=$SPACING WHERE singleton"
echo "=== RESTART FETCH AND CRAWL ==="
systemctl daemon-reload
systemctl restart oly-fetch.service
systemctl start oly-crawl.service
sleep 4
echo "=== VERIFY SERVICES ==="
systemctl is-active --quiet oly-fetch.service
systemctl is-active --quiet oly-crawl.service
curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS http://127.0.0.1:8080/readyz >/dev/null
"${PSQL[@]}" -c "SELECT budget_day,reserved_count,daily_limit,discovery_reserve,request_interval_ms FROM crawl.http_budget"
echo "Performance profile enabled; previous settings saved at $BACKUP"
