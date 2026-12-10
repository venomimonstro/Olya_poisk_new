\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='5s';
DO $check$
BEGIN
 IF NOT has_column_privilege('oly_crawl','corpus.revisions','structured_facts','INSERT')
 OR NOT has_column_privilege('oly_presentation_gate','corpus.revisions','structured_facts','SELECT')
 OR has_column_privilege('oly_search','corpus.revisions','structured_facts','SELECT')
 OR NOT has_function_privilege('oly_source_admin','crawl.source_structured_facts(bigint)','EXECUTE')
 OR has_function_privilege('oly_search','crawl.source_structured_facts(bigint)','EXECUTE')
 THEN RAISE EXCEPTION 'structured facts permission mismatch'; END IF;
END
$check$;
SET LOCAL ROLE oly_search;
SELECT count(*) AS product_query_check FROM corpus.find_products('bmw','Россия',8);
RESET ROLE;
SET LOCAL ROLE oly_source_admin;
SELECT count(*) AS missing_origin_facts FROM crawl.source_structured_facts(0);
RESET ROLE;
COMMIT;
