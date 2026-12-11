\set ON_ERROR_STOP on
-- One-time bounded acceleration for old incomplete maps, after R18 deploy.
-- No queue insertion, no permission change, no additional HTTP allowance.
BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='15s';
WITH selected AS MATERIALIZED (
 SELECT j.id FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
 WHERE j.sitemap_depth>0 AND j.state='done' AND j.sitemap_partial
 AND j.sitemap_entries>0 AND j.due_at>clock_timestamp()+interval '1 hour'
 AND j.sitemap_checked_at<=clock_timestamp()-interval '1 hour'
 AND o.allowed AND o.index_approved AND j.policy_version=o.policy_version
 AND (SELECT count(*) FROM crawl.jobs a WHERE a.origin_id=o.id)<o.discovery_limit
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url))
 ORDER BY j.sitemap_checked_at,j.id LIMIT 50 FOR UPDATE OF j SKIP LOCKED
), changed AS (
 UPDATE crawl.jobs j SET due_at=clock_timestamp() FROM selected s WHERE j.id=s.id AND j.state='done' RETURNING j.id
)
SELECT count(*) AS maps_scheduled FROM changed;
COMMIT;
