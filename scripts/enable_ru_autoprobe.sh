#!/usr/bin/env bash
set -Eeuo pipefail
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat SYSTEMD_COLORS=0
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
cd "$(dirname "$0")/.."
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc "SELECT 1 WHERE has_function_privilege('oly_crawl','crawl.claim_ru_probe(text)','EXECUTE') AND has_function_privilege('oly_crawl','crawl.reserve_ru_probe(text,text,integer)','EXECUTE') AND has_function_privilege('oly_crawl','crawl.finish_ru_probe(text,text,text,bytea,bytea,integer)','EXECUTE')" | grep -qx 1
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/check_ru_discovery.sql -f scripts/check_ru_autoprobe.sql
go version -m /opt/oly/bin/oly-service | grep -F "vcs.revision=$(git rev-parse HEAD)"
install -d -m 0755 /etc/systemd/system/oly-crawl.service.d
# Do not overbook the isolated fetch worker. Leave one spare connection.
workers=$(python3 - <<'PY'
import json
c=json.load(open("/etc/oly/crawl.json"))["concurrency"]
f=json.load(open("/etc/oly/fetch.json"))["parallel"]
room=f-c-1
print(8 if room>=8 else 6 if room>=6 else 4 if room>=4 else 1)
PY
)
printf '[Service]\nEnvironment=AIONET_RU_AUTOPROBE=REVIEWED_D2_CANARY\nEnvironment=AIONET_RU_PROBE_SCALE=REVIEWED_%s_PROBES\n' "$workers" > /etc/systemd/system/oly-crawl.service.d/90-ru-autoprobe.conf
systemctl daemon-reload
systemctl restart oly-crawl.service
systemctl is-active --quiet oly-crawl.service
bash scripts/install_ru_discovery.sh
