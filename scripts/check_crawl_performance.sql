\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='5s';
SET LOCAL ROLE oly_crawl;
SELECT daily_limit,discovery_reserve,request_interval_ms FROM crawl.http_budget WHERE singleton;
SELECT budget_day,reserved FROM crawl.discovery_budget WHERE singleton;
DO $check$
BEGIN
 IF NOT has_function_privilege(current_user,'crawl.claim_ru_probe(text)','EXECUTE') OR NOT has_function_privilege(current_user,'crawl.reserve_ru_probe(text,text,integer)','EXECUTE') OR has_column_privilege(current_user,'crawl.http_budget','daily_limit','UPDATE') OR has_column_privilege(current_user,'crawl.http_budget','discovery_reserve','UPDATE') OR has_column_privilege(current_user,'crawl.http_budget','request_interval_ms','UPDATE') OR has_table_privilege(current_user,'crawl.discovery_budget','UPDATE') THEN
  RAISE EXCEPTION 'crawl performance permission boundary failed';
 END IF;
END
$check$;
ROLLBACK;
