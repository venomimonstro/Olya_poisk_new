\set ON_ERROR_STOP on
\pset pager off
BEGIN READ ONLY;
SET LOCAL statement_timeout='10s';
SET LOCAL idle_in_transaction_session_timeout='15s';
SELECT c.enabled AS chat_enabled,(octet_length(c.api_key)>0) AS key_saved,c.model AS free_model,coalesce(nullif(c.lite_model,''),c.model) AS lite_model,coalesce(nullif(c.pro_model,''),c.model) AS pro_model,c.guest_limit,c.account_limit,c.pro_limit,b.enabled AS budget_enabled,b.paused,b.inflight,b.monthly_cap/1000000.0 AS cap_rub,b.per_request_cap/1000000.0 AS per_rub,b.spent/1000000.0 AS spent_rub,b.reserved/1000000.0 AS reserved_rub,b.budget_month
FROM ai.chat_settings c CROSS JOIN ai.budget b WHERE c.singleton AND b.singleton;
SELECT state,count(*),sum(reserved_amount)/1000000.0 AS original_reserved_rub,min(created_at) AS oldest FROM ai.requests GROUP BY state;
SELECT count(*) FILTER(WHERE r.state='unknown') AS uncertain_count,
 coalesce(sum(r.reserved_amount) FILTER(WHERE r.state='unknown'),0)/1000000.0 AS uncertain_rub,
 count(*) FILTER(WHERE r.state='reserved' AND r.created_at<clock_timestamp()-interval '10 minutes') AS stale_slots
FROM ai.requests r JOIN ai.budget b ON b.singleton AND r.budget_month=b.budget_month;
SELECT count(*) AS dialogs,count(*) FILTER(WHERE updated_at>now()-interval '1 hour') AS recent_dialogs FROM ai.chat_dialogs;
SELECT id,state,created_at,reserved_amount/1000000.0 AS reserved_rub FROM ai.requests WHERE state IN ('unknown','reserved') ORDER BY created_at LIMIT 50;
SELECT role,count(*) AS messages FROM ai.chat_messages GROUP BY role;
SELECT has_function_privilege('oly_chat','ai.configure(boolean,bigint,bigint)','EXECUTE') AS can_configure,has_function_privilege('oly_chat','ai.reserve_request(text)','EXECUTE') AS can_reserve,has_function_privilege('oly_chat','ai.finish_request(text,bigint,bigint)','EXECUTE') AS can_settle;
COMMIT;
