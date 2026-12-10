\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='5s';
DO $check$
BEGIN
 IF NOT has_column_privilege('oly_crawl','corpus.revisions','canonical_hash','INSERT')
 OR NOT has_function_privilege('oly_search','corpus.search_duplicate_signals(bigint[])','EXECUTE')
 OR has_function_privilege('oly_api_search','corpus.search_duplicate_signals(bigint[])','EXECUTE')
 THEN RAISE EXCEPTION 'duplicate signal permissions mismatch'; END IF;
END
$check$;
SET LOCAL ROLE oly_search;
SELECT count(*) AS missing_revision_duplicate_signals FROM corpus.search_duplicate_signals(ARRAY[9223372036854775807::bigint]);
RESET ROLE;
COMMIT;
