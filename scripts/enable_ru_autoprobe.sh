#!/usr/bin/env bash
set -Eeuo pipefail
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat SYSTEMD_COLORS=0
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
cd "$(dirname "$0")/.."
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc "SELECT 1 WHERE has_function_privilege('oly_crawl','crawl.claim_ru_probe(text)','EXECUTE') AND has_function_privilege('oly_crawl','crawl.reserve_ru_probe(text,text,integer)','EXECUTE') AND has_function_privilege('oly_crawl','crawl.finish_ru_probe(text,text,text,bytea,bytea,integer)','EXECUTE')" | grep -qx 1
runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 -f scripts/check_ru_discovery.sql -f scripts/check_ru_autoprobe.sql
go version -m /opt/oly/bin/oly-service | grep -F "vcs.revision=$(git rev-parse HEAD)"
install -d -m 0755 /etc/systemd/system/oly-crawl.service.d
printf '[Service]\nEnvironment=AIONET_RU_AUTOPROBE=REVIEWED_D2_CANARY\nEnvironment=AIONET_RU_PROBE_SCALE=REVIEWED_4_PROBES\n' > /etc/systemd/system/oly-crawl.service.d/90-ru-autoprobe.conf
systemctl daemon-reload
systemctl restart oly-crawl.service
systemctl is-active --quiet oly-crawl.service
bash scripts/install_ru_discovery.sh
