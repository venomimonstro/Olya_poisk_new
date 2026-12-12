\set ON_ERROR_STOP on
\pset pager off
BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='20s';
-- Root-operated, bounded; no job deletion or policy change. Protect manual
-- seeds, current documents, roots, sitemaps and all previously tried jobs.
SELECT singleton FROM crawl.capacity WHERE singleton FOR UPDATE;
WITH room AS (
 SELECT greatest(0,least(1000,(SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))-(max_pending-least(1000,max_pending/20)))) AS n
 FROM crawl.capacity WHERE singleton
), candidates AS MATERIALIZED (
 SELECT j.id FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
 WHERE j.state='queued' AND j.attempts=0 AND j.sitemap_depth=0 AND j.priority<=120
 AND j.url<>o.origin||'/' AND o.allowed AND o.index_approved
 AND j.webmaster_submitted_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM crawl.seed_audit a WHERE a.job_id=j.id)
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash)
 AND EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.published_revision_id IS NOT NULL AND d.allowed AND NOT d.crawl_hidden)
 ORDER BY j.priority,j.due_at DESC,j.id LIMIT (SELECT n FROM room) FOR UPDATE OF j SKIP LOCKED
), moved AS (
 UPDATE crawl.jobs j SET state='paused',due_at=greatest(j.due_at,clock_timestamp()+interval '2 days')
 FROM candidates c WHERE j.id=c.id AND j.state='queued' RETURNING j.id
)
SELECT count(*) AS low_priority_unstarted_jobs_deferred FROM moved;
COMMIT;
