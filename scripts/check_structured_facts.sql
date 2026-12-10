\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='5s';
DO $check$
BEGIN
 IF NOT has_column_privilege('oly_crawl','corpus.revisions','structured_facts','INSERT')
 OR NOT has_column_privilege('oly_presentation_gate','corpus.revisions','structured_facts','SELECT')
 OR has_column_privilege('oly_search','corpus.revisions','structured_facts','SELECT')
 THEN RAISE EXCEPTION 'structured facts permission mismatch'; END IF;
END
$check$;
SET LOCAL ROLE oly_search;
SELECT count(*) AS product_query_check FROM corpus.find_products('bmw','Россия',8);
RESET ROLE;
COMMIT;
