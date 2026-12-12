\set ON_ERROR_STOP on
\pset pager off
BEGIN READ ONLY;
SET LOCAL statement_timeout='30s';
SET LOCAL idle_in_transaction_session_timeout='15s';
SELECT CASE WHEN cc_release IS NOT NULL THEN 'common_crawl' ELSE 'local_links' END AS provenance,state,reason,count(*) FROM crawl.discovery_pool GROUP BY 1,2,3 ORDER BY 1,2,4 DESC;
SELECT count(*) AS registered,count(*) FILTER(WHERE allowed AND index_approved) AS approved FROM crawl.origins;
SELECT count(DISTINCT d.origin_id) AS sites_with_publication FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id WHERE d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL AND o.allowed AND o.index_approved;
SELECT * FROM crawl.discovery_budget;
SELECT budget_day,reserved_count,daily_limit,discovery_reserve FROM crawl.http_budget;
COMMIT;
