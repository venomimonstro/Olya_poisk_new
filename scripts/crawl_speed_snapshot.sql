\pset pager off
\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL idle_in_transaction_session_timeout='15s';
SET LOCAL statement_timeout='15s';
SELECT clock_timestamp() AS measured_at;
SELECT budget_day,reserved_count,daily_limit,discovery_reserve,request_interval_ms FROM crawl.http_budget;
SELECT * FROM crawl.discovery_budget;
SELECT state,count(*) FROM crawl.jobs GROUP BY state;
SELECT count(*) AS documents,count(*) FILTER(WHERE d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL AND o.allowed AND o.index_approved) AS published,count(DISTINCT d.origin_id) FILTER(WHERE d.allowed AND NOT d.crawl_hidden AND d.published_revision_id IS NOT NULL AND o.allowed AND o.index_approved) AS published_origins FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id;
SELECT quality_reason,count(*) FROM crawl.jobs WHERE quality_reason<>'' GROUP BY quality_reason;
SELECT count(*) AS outbox FROM corpus.index_outbox;
COMMIT;
