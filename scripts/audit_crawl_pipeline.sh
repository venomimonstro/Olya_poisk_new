#!/usr/bin/env bash
set -Eeuo pipefail
cd "$(dirname "$0")/.."
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/audit_crawl_pipeline.sql
echo '=== CRAWL OBSERVATIONS (last hour, up to 20000 log lines) ==='
journalctl -u oly-crawl --since '1 hour ago' -n 20000 --no-pager -o cat | python3 -c '
import re,sys,collections
out,errors,quality=collections.Counter(),collections.Counter(),collections.Counter()
committed=0
for line in sys.stdin:
    m=re.search(r"\boutcome=(\S+) HTTP=(\d+)",line)
    if m:out[m.groups()]+=1
    m=re.search(r"\bstage=(\S+).*\berror=(\S+)",line)
    if m:errors[m.groups()]+=1
    m=re.search(r"\bquality_reason=(\S+)",line)
    if m:quality[m.group(1)]+=1
    if "document_committed=true" in line:committed+=1
print("committed observations:",committed)
for name,counts in [("outcome / HTTP",out),("stage / error",errors),("quality reasons",quality)]:
    print(name)
    for key,n in counts.most_common(25):print(key,n)
'
