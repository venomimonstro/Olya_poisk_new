-- Explicit local operator audit, not an online request path.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='60s';
SET LOCAL lock_timeout='2s';
SET LOCAL search_path=pg_catalog;
DO $$ BEGIN
 IF current_user <> 'oly_baseline' THEN RAISE EXCEPTION 'dedicated baseline role required'; END IF;
END $$;
WITH eligible AS (
 SELECT count(*) AS n
 FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND d.policy_version=r.policy_version AND o.policy_version=r.origin_policy_version AND r.indexed_at IS NOT NULL
), queue AS (
 SELECT count(*) AS retained, count(*) FILTER(WHERE state IN ('queued','leased')) AS pending,
 count(*) FILTER(WHERE state='queued' AND due_at<=transaction_timestamp()) AS queued_due,
 count(*) FILTER(WHERE state='leased' AND lease_until<=transaction_timestamp()) AS expired,
 count(*) FILTER(WHERE state='paused') AS paused,
 count(*) FILTER(WHERE state='failed') AS failed,
 count(*) FILTER(WHERE sitemap_depth>0) AS sitemaps,
 min(due_at) FILTER(WHERE state='queued') AS oldest_due
 FROM crawl.jobs
), outbox AS (
 SELECT count(*) AS total,count(*) FILTER(WHERE due_at<=transaction_timestamp()) AS due,
 min(created_at) AS oldest
 FROM corpus.index_outbox
), rels AS (
 SELECT n.nspname||'.'||c.relname AS name, pg_total_relation_size(c.oid) AS bytes
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname IN ('crawl','corpus') AND c.relkind='r'
)
SELECT jsonb_build_object(
 'schema',1,'snapshot_at',transaction_timestamp(),
 'eligible_published',(SELECT n FROM eligible),
 'origins',(SELECT jsonb_build_object('known',count(*),'approved',count(*) FILTER(WHERE allowed AND index_approved)) FROM crawl.origins),
 'queue',(SELECT to_jsonb(q) FROM queue q),
 'capacity',(SELECT jsonb_build_object('max_pending',max_pending,'max_per_origin',max_per_origin,'max_retained',max_retained) FROM crawl.capacity WHERE singleton),
 'http_budget',(SELECT jsonb_build_object('day',budget_day,'reserved',reserved_count,'daily_limit',daily_limit) FROM crawl.http_budget WHERE singleton),
 'outbox',(SELECT to_jsonb(o) FROM outbox o),
 'relation_bytes',(SELECT coalesce(jsonb_object_agg(name,bytes),'{}'::jsonb) FROM rels)
);
COMMIT;
