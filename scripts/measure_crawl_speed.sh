#!/usr/bin/env bash
set -Eeuo pipefail
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
seconds=${1:-120}
[[ "$seconds" =~ ^[0-9]{1,4}$ ]] && (( seconds>=30 && seconds<=600 ))
export PAGER=cat PSQL_PAGER=cat
PSQL=(runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1)
snapshot(){
 "${PSQL[@]}" -At -F ' ' -c "SELECT extract(epoch FROM clock_timestamp())::bigint,b.budget_day,b.reserved_count,(SELECT count(*) FROM corpus.documents),(SELECT count(*) FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id WHERE d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL AND o.allowed AND o.index_approved),(SELECT count(*) FROM corpus.index_outbox) FROM crawl.http_budget b WHERE b.singleton"
}
echo '=== BEFORE ==='
before=$(snapshot);echo "$before"
free -m
uptime
sleep "$seconds"
echo '=== AFTER ==='
after=$(snapshot);echo "$after"
free -m
uptime
python3 - "$before" "$after" <<'PY'
import sys
a,b=(x.split() for x in sys.argv[1:])
dt=int(b[0])-int(a[0])
if dt<=0:raise SystemExit("Invalid measurement clock")
print("elapsed_seconds:",dt)
for i,name in [(3,"new_documents"),(4,"net_published"),(5,"outbox_change")]:
    delta=int(b[i])-int(a[i])
    print(name,delta,"per_hour",round(delta*3600/dt,1))
if a[1]==b[1]:
    delta=int(b[2])-int(a[2])
    print("reserved_http",delta,"per_second",round(delta/dt,3))
    if delta==0:print("No HTTP permits during interval: inspect budget, pacing and worker status.")
    if delta>0:print("net_published_per_1000_reserved",round(1000*(int(b[4])-int(a[4]))/delta,2))
else:print("UTC budget rollover; HTTP delta not comparable")
PY
"${PSQL[@]}" -f scripts/crawl_speed_snapshot.sql
