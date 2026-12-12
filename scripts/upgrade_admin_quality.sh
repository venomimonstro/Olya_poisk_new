#!/usr/bin/env bash
# Explicit operator maintenance: no CI, no deletion of existing index or source policies.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
export PAGER=cat PSQL_PAGER=cat PGCLIENTENCODING=UTF8
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
exec 9>/run/lock/aionet-admin-quality.lock
flock -n 9 || { echo "Another upgrade is running" >&2; exit 1; }
BUILD=$(mktemp -d)
BACKUP="/root/aionet-quality-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
UNITS=(oly-source-admin.service oly-search.service oly-worker.service oly-crawl.service oly-fetch.service)
STOPPED=0
CHANGED=0
CORE_OK=0
CATALOG=0
DISCOVERY=0
if systemctl is-active --quiet oly-catalog.timer; then CATALOG=1; fi
if systemctl is-active --quiet oly-discovery.timer; then DISCOVERY=1; fi
restore(){
 rc=$?
 trap - EXIT
 set +e
 if [[ $CORE_OK == 0 && $STOPPED == 1 ]]; then
   echo "Core deployment failed; restoring previous binaries. Additive migrations are retained." >&2
   journalctl -u oly-source-admin -u oly-search -u oly-crawl -u oly-worker -n 50 --no-pager >&2
   systemctl stop "${UNITS[@]}"
   if [[ $CHANGED == 1 ]]; then
     for name in oly-service oly-source oly-fetch; do
       install -o root -g root -m 0555 "$BACKUP/$name" "/opt/oly/bin/$name.restore" &&
       mv -f "/opt/oly/bin/$name.restore" "/opt/oly/bin/$name"
     done
   fi
   systemctl daemon-reload
for unit in "${UNITS[@]}"; do
    if systemctl is-failed --quiet "$unit"; then systemctl reset-failed "$unit"; fi
  done
   systemctl start oly-fetch.service oly-worker.service oly-crawl.service oly-search.service oly-source-admin.service || echo "Rollback service start failed; inspect systemctl status" >&2
   if [[ $CATALOG == 1 ]]; then systemctl start oly-catalog.timer; fi
   if [[ $DISCOVERY == 1 ]]; then systemctl start oly-discovery.timer; fi
 fi
 rm -rf "$BUILD"
 echo "Backup: $BACKUP"
 exit "$rc"
}
trap restore EXIT
trap 'echo "FAILED line=$LINENO command=$BASH_COMMAND" >&2' ERR
echo "=== REVISION ==="
HEAD=$(git rev-parse HEAD)
echo "TARGET_REVISION=$HEAD"
echo "=== SYSTEMD PREFLIGHT ==="
systemctl daemon-reload
for unit in "${UNITS[@]}"; do
  if [[ $(systemctl show -p LoadState --value "$unit") != loaded ]]; then
    echo "Missing or invalid unit: $unit; refusing to stop services" >&2
    exit 1
  fi
done
echo "=== TEST AND BUILD ==="
python3 -m unittest discover -s scripts -p test_check_crawl_preview.py
python3 -m unittest discover -s scripts -p test_prepare_curlie_seeds.py
python3 -m unittest discover -s scripts -p test_prepare_category_seeds.py
python3 -m unittest discover -s scripts -p test_import_category_seeds.py
python3 -m unittest discover -s scripts -p test_activate_category_seeds.py
python3 -m unittest discover -s scripts -p test_live_search_lab.py
python3 -m unittest discover -s scripts -p test_relevance_audit.py
python3 -m unittest discover -s scripts -p test_crawl_performance_profile.py
if command -v node >/dev/null;then node extensions/liveinternet-aionet/parser.test.cjs;fi
bash -n scripts/upgrade_admin_quality.sh scripts/repair_ai_admin.sh
run_go_tests(){
 go test -json -count=1 -tags olyzstd ./internal/maps ./internal/mapsimport ./internal/business ./internal/projectstats ./internal/wordstat ./internal/sourceadmin ./internal/fetch ./internal/fetchrpc ./internal/htmltext ./internal/document ./internal/crawlpolicy ./internal/discovery ./internal/sitemap ./internal/ingest ./internal/frontier ./internal/search ./internal/websearch ./internal/servicerun ./internal/olychat ./internal/ai ./internal/runtimecfg ./internal/webmaster ./internal/workspaceweb
}
if [[ -n "${AIONET_DIAGNOSTIC_RUN:-}" ]];then
 run_go_tests > "$AIONET_DIAGNOSTIC_RUN/go-tests.jsonl" 2>&1 || { echo "Go tests failed: $AIONET_DIAGNOSTIC_RUN/go-tests.jsonl";python3 scripts/summarize_go_failures.py "$AIONET_DIAGNOSTIC_RUN/go-tests.jsonl" || true;exit 1; }
 echo "Go tests passed; detailed log: $AIONET_DIAGNOSTIC_RUN/go-tests.jsonl"
else
 run_go_tests
fi
for name in oly-source oly-service oly-fetch; do
 go build -trimpath -tags olyzstd -o "$BUILD/$name" "./cmd/$name"
 go version -m "$BUILD/$name" | grep -F "vcs.revision=$HEAD"
 cp -a "/opt/oly/bin/$name" "$BACKUP/$name"
done
python3 scripts/migrate.py --plan >/dev/null
echo "=== BACKUP DB ==="
runuser -u postgres -- pg_dump -h /var/run/postgresql -p 55432 -d aionet -Fc > "$BACKUP/aionet.dump"
pg_restore --list "$BACKUP/aionet.dump" >/dev/null
echo "=== DRAIN DATABASE USERS BEFORE MIGRATIONS ==="
STOPPED=1
if [[ $CATALOG == 1 ]]; then systemctl stop oly-catalog.timer; fi
systemctl stop oly-catalog.service || true
if [[ $(systemctl show -p LoadState --value oly-maps-import.service) == loaded ]];then systemctl stop oly-maps-import.timer oly-maps-import.service;fi
if [[ $DISCOVERY == 1 ]]; then systemctl stop oly-discovery.timer; fi
if [[ $(systemctl show -p LoadState --value oly-discovery.service) == loaded ]]; then systemctl stop oly-discovery.service; fi
systemctl stop "${UNITS[@]}"
# Refuse to kill unknown database sessions. A suspended manual psql audit
# may retain AccessShareLock until its transaction is ended by its owner.
echo "=== APPLY ADDITIVE MIGRATIONS ==="
env -i PATH=/usr/local/bin:/usr/bin:/bin LANG=C.UTF-8 \
 PGSERVICE=aionet_admin PGSERVICEFILE=/etc/oly/secrets/postgres-admin.conf \
 OLY_MIGRATION_CONFIRM=REVIEWED_BACKUP_AND_MAINTENANCE python3 scripts/migrate.py --apply || {
 echo "Migration failed. Remaining database transactions (no query text):" >&2
 runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -c "SELECT pid,usename,application_name,state,xact_start,wait_event_type,wait_event FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND xact_start IS NOT NULL ORDER BY xact_start" >&2 || true
 exit 1
}
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc \
 "SELECT 1 WHERE to_regprocedure('corpus.search_context(bigint[])') IS NOT NULL AND has_function_privilege('oly_search','corpus.search_context(bigint[])','EXECUTE') AND has_function_privilege('oly_source_admin','crawl.source_contexts(bigint[])','EXECUTE')" | grep -qx 1
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -f scripts/check_classifiers.sql
echo "=== QUALITY GATE SCHEMA AND ROLE CHECK ==="
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -f scripts/check_quality_gate.sql
echo "=== DUPLICATE SIGNAL SCHEMA AND ROLE CHECK ==="
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -f scripts/check_duplicate_signals.sql
echo "=== STRUCTURED FACTS CHECK ==="
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -f scripts/check_structured_facts.sql
# Services were drained before DDL.
CHANGED=1
for name in oly-source oly-service oly-fetch; do
 install -o root -g root -m 0555 "$BUILD/$name" "/opt/oly/bin/$name.new"
 mv -f "/opt/oly/bin/$name.new" "/opt/oly/bin/$name"
done
systemctl daemon-reload
for unit in "${UNITS[@]}"; do
    if systemctl is-failed --quiet "$unit"; then systemctl reset-failed "$unit"; fi
  done
systemctl start oly-fetch.service oly-worker.service oly-crawl.service oly-search.service oly-source-admin.service
if [[ $CATALOG == 1 ]]; then systemctl start oly-catalog.timer; fi
if [[ $DISCOVERY == 1 ]]; then systemctl start oly-discovery.timer; fi
echo "=== VERIFY SEARCH AND SOURCE ADMIN ==="
READY=0
for n in $(seq 1 25); do
 if curl --noproxy '*' --connect-timeout 2 --max-time 4 -fs http://127.0.0.1:8080/readyz >/dev/null; then READY=1; break; fi
 sleep 1
done
[[ $READY == 1 ]]
# Verify actual executable identity and private readiness before committing.
for unit in "${UNITS[@]}"; do
 systemctl is-active --quiet "$unit"
 pid=$(systemctl show -p MainPID --value "$unit")
 [[ "$pid" =~ ^[1-9][0-9]*$ ]]
 name=oly-service
 if [[ "$unit" == oly-source-admin.service ]]; then name=oly-source; fi
 if [[ "$unit" == oly-fetch.service ]];then name=oly-fetch;fi
 cmp -s "/proc/$pid/exe" "$BUILD/$name"
 echo "RUNNING $unit revision=$HEAD pid=$pid"
done
# Keep a healthy core installed if an external proxy or diagnostic fails.
CORE_OK=1
echo "Core binaries installed and running; checking public routes separately."
ROUTES_OK=1
python3 scripts/check_crawl_preview.py "$IP" || ROUTES_OK=0
echo "Public route checks: $ROUTES_OK"
echo "=== PUBLIC PRODUCT QUERY CHECK ==="
PRODUCT_OK=1
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -c "SET ROLE oly_search; SELECT count(*) FROM corpus.find_products('bmw','Россия',8);" || PRODUCT_OK=0
echo "=== VERIFY NEW SERP AND PRODUCT UI ==="
UI_OK=1
python3 scripts/check_search_ui.py || UI_OK=0
echo "=== SCHEDULE BOUNDED RE-EXTRACTION (OPT-IN) ==="
REFRESH_OK=1
REFRESH_LIMIT=${AIONET_REEXTRACT_LIMIT:-0}
if [[ ! "$REFRESH_LIMIT" =~ ^(0|[1-9][0-9]{0,2})$ ]] || (( REFRESH_LIMIT > 200 )); then
 echo "Invalid AIONET_REEXTRACT_LIMIT: use 0..200" >&2; REFRESH_OK=0
elif (( REFRESH_LIMIT == 0 )); then
 echo "Existing pages not requeued; conserve HTTP budget."
else
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -v refresh_limit="$REFRESH_LIMIT" <<'SQL' || REFRESH_OK=0
BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='15s';
WITH candidates AS (
 SELECT j.id FROM crawl.jobs j
 JOIN crawl.origins o ON o.id=j.origin_id
 JOIN corpus.documents d ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND d.url=j.url
 WHERE j.state='done' AND j.sitemap_depth=0 AND o.allowed AND o.index_approved
 AND d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL
 ORDER BY j.due_at,j.id LIMIT :refresh_limit FOR UPDATE OF j SKIP LOCKED
), changed AS (
 UPDATE crawl.jobs j SET due_at=LEAST(j.due_at,clock_timestamp()),etag_v1='',etag_revision_id=NULL,etag_full_at=NULL
 FROM candidates c WHERE j.id=c.id AND j.state='done' RETURNING j.id
)
SELECT count(*) AS scheduled_for_fresh_extraction FROM changed;
COMMIT;
SQL
fi
echo "=== PUBLIC COVERAGE SQL CHECK ==="
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -P pager=off -c "SET ROLE oly_search; SELECT * FROM corpus.public_index_coverage();" || echo "Coverage SQL failed; inspect search journal" >&2
echo "=== CRAWL QUALITY AUDIT ==="
AUDIT_OK=1
runuser -u postgres -- psql -X -p 55432 -d aionet -P pager=off -v ON_ERROR_STOP=1 < scripts/audit_content.sql || AUDIT_OK=0
echo "=== WORKSPACE REGION UPDATE ==="
WORKSPACE_OK=1
if systemctl is-active --quiet oly-workspace.service; then
 bash scripts/upgrade_workspace_region.sh || WORKSPACE_OK=0
else
 echo "Workspace not running; region settings available when separately deployed."
fi
echo "=== POLZA AI ADMIN ==="
AI_OK=1
bash scripts/repair_ai_admin.sh "$IP" || AI_OK=0
echo "=== VERIFY SEARCH HTTPS AFTER NGINX RELOAD ==="
PUBLIC_ORIGIN="https://$IP"
if [[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]];then
 PUBLIC_ORIGIN=https://aionet.ru
 # The domain has its own SNI certificate. IP TLS is not the canonical
 # public readiness gate once the reviewed domain vhost is configured.
 SEARCH_OK=0
 if AIONET_SKIP_FAVICON_CHECK=1 bash scripts/check_aionet_domain.sh "$IP";then SEARCH_OK=1;else AI_OK=0;fi
else
if [[ $AI_OK == 1 ]]; then
 bash scripts/repair_public_https.sh "$IP" || true
 bash scripts/fix_public_ai.sh "$IP" || AI_OK=0
fi
SEARCH_OK=0
for addr in 127.0.0.1 "$IP"; do
 if curl --noproxy '*' --connect-timeout 2 --max-time 8 -fsS --cacert /etc/oly/tls/ip-preview.crt --resolve "$IP:443:$addr" "https://$IP/search?q=BMW" -o "$BUILD/serp.html" && grep -q '<title>' "$BUILD/serp.html"; then
   SEARCH_OK=1
   echo "Search HTTPS verified via $addr"
   break
 fi
done
fi # canonical domain or legacy IP verification
if [[ $SEARCH_OK != 1 ]]; then
 ROUTES_OK=0
 echo "Search HTTPS unavailable from VPS; inspecting listener (not proof of external reachability)." >&2
 ss -ltnp '( sport = :443 or sport = :8443 )' || true
 nginx -t || true
 systemctl status nginx --no-pager -l || true
fi
if [[ $AI_OK != 1 || $AUDIT_OK != 1 || $REFRESH_OK != 1 || $ROUTES_OK != 1 || $WORKSPACE_OK != 1 || $PRODUCT_OK != 1 || $UI_OK != 1 ]]; then
 echo "Core remains installed; audit=$AUDIT_OK AI=$AI_OK refresh=$REFRESH_OK routes=$ROUTES_OK workspace=$WORKSPACE_OK products=$PRODUCT_OK ui=$UI_OK. Inspect the failed stage above." >&2
 exit 1
fi
echo "Admin: https://$IP:8443/"
echo "Polza AI: https://$IP:8443/ai-admin"
echo "Search: $PUBLIC_ORIGIN/"
echo "Deployment and route checks completed. Re-extraction is opt-in."
