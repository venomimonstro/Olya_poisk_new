#!/usr/bin/env bash
# Targeted upgrade; no rebuild/restart of crawler or modification of its index.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo 'Run as root' >&2;exit 1; }
IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat
exec 9>/run/lock/aionet-admin-quality.lock
flock -n 9 || { echo 'Another maintenance is running';exit 1; }
psql_admin(){ runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 "$@"; }
# Refuse unexpected pending migrations, since this maintenance does not drain the crawler.
latest=$(python3 scripts/migrate.py --plan | tail -n 1 | awk '{print $2}')
[[ "$latest" == 0108_ai_budget_resilience.sql ]] || { echo 'Unexpected migration head; use full reviewed upgrade';exit 1; }
psql_admin -Atq <<'SQL' | grep -qx 1
SELECT 1 WHERE (SELECT count(*) FROM oly_meta.migrations WHERE module='core' AND name<'0108_')=107
AND NOT EXISTS(SELECT 1 FROM oly_meta.migrations WHERE module='core' AND name>'0108_ai_budget_resilience.sql');
SQL
bash -n scripts/repair_ai_admin.sh scripts/fix_public_ai.sh scripts/recover_olya_ai.sh
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly
go test -count=1 -tags olyzstd ./internal/ai ./internal/olychat
backup="/root/aionet-ai-resilience-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$backup"
runuser -u postgres -- pg_dump -h /var/run/postgresql -p 55432 -d aionet -Fc -n ai > "$backup/ai.dump"
pg_restore --list "$backup/ai.dump" > "$backup/contents"
echo "AI schema/data backup: $backup"
# Replace only existing budget functions transactionally. Verify all previous
# migration checksums using the normal migrator; no DDL touches crawler tables.
env -i PATH=/usr/local/bin:/usr/bin:/bin LANG=C.UTF-8 \
 PGSERVICE=aionet_admin PGSERVICEFILE=/etc/oly/secrets/postgres-admin.conf \
 OLY_MIGRATION_CONFIRM=REVIEWED_BACKUP_AND_MAINTENANCE python3 scripts/migrate.py --apply
psql_admin -Atq <<'SQL' | grep -qx 1
SELECT 1 WHERE EXISTS(SELECT 1 FROM oly_meta.migrations WHERE module='core' AND name='0108_ai_budget_resilience.sql')
AND has_function_privilege('oly_chat','ai.reserve_request(text)','EXECUTE')
AND has_function_privilege('oly_chat','ai.finish_request(text,bigint,bigint)','EXECUTE')
AND NOT has_function_privilege('oly_chat','ai.reconcile(text,bigint,text)','EXECUTE')
AND NOT has_any_column_privilege('oly_chat','ai.requests','UPDATE,INSERT');
SQL
bash scripts/repair_ai_admin.sh "$IP"
bash scripts/fix_public_ai.sh "$IP"
python3 scripts/check_olya_ai_dialog.py "$IP"
psql_admin -f scripts/audit_olya_ai.sql
echo 'AI resilience installed. No paid completion requested.'
