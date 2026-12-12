#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
target=${1:-1000000}
[[ "$target" =~ ^[0-9]{1,7}$ ]] && ((target>=1 && target<=1000000))
export PAGER=cat PSQL_PAGER=cat
exec 8>/run/lock/aionet-commoncrawl.lock
flock -n 8 || { echo 'Common Crawl import already running'; exit 1; }
PSQL=(runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1)
"${PSQL[@]}" -Atqc "SELECT 1 WHERE to_regprocedure('crawl.import_cc_ru_candidates(text[])') IS NOT NULL" | grep -qx 1
dir=/var/lib/oly-discovery-import
install -d -o root -g root -m 0700 "$dir"
archive="$dir/cc-main-2026-sep-oct-nov-domain-vertices.txt.gz"
room=$("${PSQL[@]}" -Atqc "SELECT greatest(0,2000000-collected) FROM crawl.discovery_cursor WHERE singleton")
[[ "$room" =~ ^[0-9]+$ ]]
if ((room<target));then target=$room;fi
if ((target>0));then
 python3 -u scripts/download_commoncrawl_ru.py "$archive"
 nice -n 15 python3 -u scripts/import_commoncrawl_ru.py "$archive" --target "$target"
else
 echo "Candidate pool is full; no download necessary"
fi
"${PSQL[@]}" -f scripts/audit_commoncrawl_ru.sql
