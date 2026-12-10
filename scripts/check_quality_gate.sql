\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='5s';
DO $check$
BEGIN
 IF NOT has_column_privilege('oly_crawl','crawl.jobs','quality_reason','UPDATE')
 OR NOT has_column_privilege('oly_crawl','crawl.jobs','quality_rejected_at','UPDATE')
 OR NOT has_function_privilege('oly_source_admin','crawl.source_quality_rejections(bigint)','EXECUTE')
 OR has_function_privilege('oly_search','crawl.source_quality_rejections(bigint)','EXECUTE')
 OR has_column_privilege('oly_source_admin','crawl.jobs','quality_reason','UPDATE')
 THEN RAISE EXCEPTION 'quality gate role permissions mismatch'; END IF;
END
$check$;
SET LOCAL ROLE oly_source_admin;
SELECT count(*) AS empty_origin_quality_count FROM crawl.source_quality_rejections(0);
RESET ROLE;
COMMIT;
