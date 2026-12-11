\pset pager off
\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL idle_in_transaction_session_timeout='15s';
SET LOCAL statement_timeout='30s';
WITH job AS (SELECT origin_id,count(*) AS jobs FROM crawl.jobs GROUP BY origin_id), docs AS (SELECT origin_id,count(*) FILTER(WHERE allowed AND NOT crawl_hidden AND published_revision_id IS NOT NULL) AS published FROM corpus.documents GROUP BY origin_id)
SELECT count(*) FILTER(WHERE o.allowed AND o.index_approved) AS approved,count(*) FILTER(WHERE o.allowed AND o.index_approved AND j.jobs IS NULL) AS approved_no_jobs,count(*) FILTER(WHERE o.allowed AND o.index_approved AND coalesce(d.published,0)=0) AS approved_no_publication,count(*) FILTER(WHERE o.allowed AND o.index_approved AND d.published>0) AS sites_with_publication FROM crawl.origins o LEFT JOIN job j ON j.origin_id=o.id LEFT JOIN docs d ON d.origin_id=o.id;
SELECT state,count(*) FROM crawl.jobs GROUP BY state;
SELECT * FROM crawl.capacity;
SELECT * FROM crawl.http_budget;
SELECT quality_reason,count(*) FROM crawl.jobs WHERE quality_reason<>'' GROUP BY quality_reason;
SELECT count(*) AS waiting_index FROM corpus.index_outbox;
COMMIT;
