\set ON_ERROR_STOP on
-- Read-only contract check; no synthetic domains or actual network.
DO $verify$
BEGIN
 IF NOT has_function_privilege('oly_crawl','crawl.claim_ru_probe(text)','EXECUTE') OR NOT has_function_privilege('oly_crawl','crawl.reserve_ru_probe(text,text,integer)','EXECUTE') OR NOT has_function_privilege('oly_crawl','crawl.finish_ru_probe(text,text,text,bytea,bytea,integer)','EXECUTE') THEN RAISE EXCEPTION 'probe role unavailable'; END IF;
 IF has_table_privilege('oly_crawl','crawl.discovery_pool','UPDATE') OR has_function_privilege('oly_crawl','crawl.import_source_batch(text[],text,boolean,integer)','EXECUTE') THEN RAISE EXCEPTION 'unbounded admission privilege'; END IF;
 IF EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.state='admitted' AND (p.approved_origin_id IS NULL OR p.home_hash IS NULL OR p.inner_hash IS NULL OR p.home_hash=p.inner_hash)) THEN RAISE EXCEPTION 'incomplete admission evidence'; END IF;
END
$verify$;
