\pset pager off
\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL idle_in_transaction_session_timeout='15s';
SET LOCAL statement_timeout='15s';
SELECT state,reason,count(*) AS domains FROM crawl.discovery_pool GROUP BY state,reason ORDER BY state,domains DESC;
SELECT * FROM crawl.discovery_budget;
SELECT budget_day,reserved_count,daily_limit FROM crawl.http_budget;
SELECT count(*) AS admitted_with_publication FROM crawl.discovery_pool p WHERE p.state='admitted' AND EXISTS(SELECT 1 FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id WHERE d.origin_id=p.approved_origin_id AND d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL AND o.allowed AND o.index_approved);
COMMIT;
