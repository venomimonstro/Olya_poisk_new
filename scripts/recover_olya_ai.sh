#!/usr/bin/env bash
# Root-only audited recovery. Never guess the provider charge.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo 'Run as root' >&2;exit 1; }
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat
exec 8>/run/lock/aionet-ai-budget-recovery.lock
flock -n 8 || { echo 'Recovery already running';exit 1; }
psql_admin(){ runuser -u postgres -- psql -X -P pager=off -p 55432 -d aionet -v ON_ERROR_STOP=1 "$@"; }
mode=--resume
if [[ $# -gt 0 ]];then mode=$1;fi
case "$mode" in
 --resume) [[ $# -le 1 ]] ;;
 --reconcile) [[ $# == 3 ]] || { echo 'Usage: --reconcile REQUEST_ID ACTUAL_COST_RUB';exit 2; } ;;
 *) echo 'Usage: recover_olya_ai.sh [--resume | --reconcile REQUEST_ID ACTUAL_COST_RUB]';exit 2;;
esac
if [[ "$mode" == "--reconcile" ]];then
 id=$2
 [[ "$id" =~ ^[a-f0-9]{32}$ ]] || { echo 'Invalid reservation ID';exit 2; }
 cost=$(python3 - "$3" <<'PY'
import re,sys
from decimal import Decimal,ROUND_CEILING
s=sys.argv[1]
if not re.fullmatch(r'[0-9]{1,7}(?:\.[0-9]{1,12})?',s):
    raise SystemExit('Enter verified actual amount in RUB, decimal point')
n=int((Decimal(s)*1000000).to_integral_value(rounding=ROUND_CEILING))
if not 0<=n<=1000000000000:raise SystemExit('Amount out of range')
print(n)
PY
 )
 psql_admin -Atq -v rid="$id" <<'SQL' | grep -qx 1
SELECT 1 FROM ai.requests r CROSS JOIN ai.budget b
WHERE r.id=:'rid' AND b.singleton AND r.budget_month=b.budget_month
AND (r.state='unknown' OR (r.state='reserved' AND r.created_at<clock_timestamp()-interval '10 minutes'));
SQL
 echo "Reservation $id; verified charge: $3 RUB."
 echo 'Compare the timestamp and charge with the provider billing history first. Zero is allowed only for a confirmed free/failed request.'
 read -r -p 'Type VERIFIED to confirm the actual charge: ' confirmation
 [[ "$confirmation" == VERIFIED ]] || { echo 'Canceled; no changes.';exit 1; }
 chat_active=0
 search_active=0
 if systemctl is-active --quiet oly-chat.service;then chat_active=1;fi
 if systemctl is-active --quiet oly-search.service;then search_active=1;fi
 restore(){
  rc=$?
  trap - EXIT
  if ((search_active));then systemctl start oly-search.service || rc=1;fi
  if ((chat_active));then systemctl start oly-chat.service || rc=1;fi
  exit "$rc"
 }
 trap restore EXIT
 if ((chat_active));then systemctl stop oly-chat.service;fi
 if ((search_active));then systemctl stop oly-search.service;fi
 psql_admin -v rid="$id" -v micro="$cost" <<'SQL'
BEGIN;
SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='15s';
SELECT singleton FROM ai.budget WHERE singleton FOR UPDATE;
SELECT ai.configure(false,monthly_cap,per_request_cap) FROM ai.budget WHERE singleton;
SELECT ai.reconcile(:'rid',:'micro'::bigint,'Operator verified actual provider billing in recovery script');
COMMIT;
SQL
fi
psql_admin <<'SQL'
BEGIN;
SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='15s';
SELECT singleton FROM ai.chat_settings WHERE singleton FOR SHARE;
SELECT singleton FROM ai.budget WHERE singleton FOR UPDATE;
SELECT CASE WHEN c.enabled AND c.api_key<>'' AND b.inflight=0 AND b.reserved=0 AND b.spent+b.per_request_cap<=b.monthly_cap
 AND NOT EXISTS(SELECT 1 FROM ai.requests WHERE state IN ('reserved','unknown')) THEN 'true' ELSE 'false' END AS can_resume
FROM ai.chat_settings c CROSS JOIN ai.budget b WHERE c.singleton AND b.singleton \gset
\if :can_resume
SELECT ai.configure(true,monthly_cap,per_request_cap) FROM ai.budget WHERE singleton;
\echo AI budget safely resumed.
\else
\echo AI budget not resumed: disabled, missing key, unresolved charges, or insufficient remaining cap.
\endif
COMMIT;
SQL
psql_admin -f scripts/audit_olya_ai.sql
