BEGIN;
CREATE OR REPLACE FUNCTION project.refresh_discovery_snapshot() RETURNS void
LANGUAGE sql SET search_path=pg_catalog AS $$
 WITH pool AS MATERIALIZED (
 SELECT count(*) AS candidates,
 count(*) FILTER(WHERE cc_release IS NOT NULL) AS common_crawl,
 count(*) FILTER(WHERE li_observed) AS liveinternet,
 count(*) FILTER(WHERE state='pending') AS pending,
 count(*) FILTER(WHERE state='retry') AS retry,
 count(*) FILTER(WHERE state='probing') AS probing,
 count(*) FILTER(WHERE state='review') AS review,
 count(*) FILTER(WHERE state='rejected') AS rejected,
 count(*) FILTER(WHERE state='admitted') AS admitted,
 count(*) FILTER(WHERE state IN ('pending','retry') AND attempts<3 AND next_probe_at<=clock_timestamp()) AS due,
 count(*) FILTER(WHERE state='retry' AND reason='capacity') AS capacity_wait,
 count(*) FILTER(WHERE state='admitted' AND checked_at>=clock_timestamp()-interval '1 hour') AS admitted_hour,
 count(*) FILTER(WHERE state='admitted' AND checked_at>=clock_timestamp()-interval '24 hours') AS admitted_day
 FROM crawl.discovery_pool
 ), docs AS MATERIALIZED (
 SELECT count(*) AS stored,
 count(*) FILTER(WHERE r.id IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version) AS pages,
 count(DISTINCT d.origin_id) FILTER(WHERE r.id IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version) AS published_sites
 FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id
 LEFT JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 ), origins AS MATERIALIZED (
 SELECT count(*) AS sites,count(*) FILTER(WHERE allowed AND index_approved) AS approved FROM crawl.origins
 ), jobs AS MATERIALIZED (
 SELECT count(*) AS retained,
 count(*) FILTER(WHERE j.state='queued') AS queued,
 count(*) FILTER(WHERE j.state='leased') AS leased,
 count(*) FILTER(WHERE j.state='done') AS done,
 count(*) FILTER(WHERE j.state='failed') AS failed,
 count(*) FILTER(WHERE j.state='paused') AS paused,
 count(*) FILTER(WHERE j.state='queued' AND j.due_at<=clock_timestamp() AND j.attempts<5 AND o.allowed AND o.index_approved AND o.next_allowed_at<=clock_timestamp() AND o.http_next_at<=clock_timestamp() AND (o.active_until IS NULL OR o.active_until<=clock_timestamp())) AS scheduler_due
 FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
 ), snap AS MATERIALIZED (
 SELECT clock_timestamp() AS stamp,to_jsonb(pool)||to_jsonb(docs)||to_jsonb(origins)||to_jsonb(jobs)||
 jsonb_build_object('pending_limit',c.max_pending,'retained_limit',c.max_retained,
 'http_used',CASE WHEN b.budget_day=(now() AT TIME ZONE 'UTC')::date THEN b.reserved_count ELSE 0 END,
 'http_limit',b.daily_limit,'discovery_used',CASE WHEN db.budget_day=(now() AT TIME ZONE 'UTC')::date THEN db.reserved ELSE 0 END,'discovery_limit',b.discovery_reserve,
 'outbox',(SELECT count(*) FROM corpus.index_outbox),
 'reasons',(SELECT coalesce(jsonb_object_agg(reason,n),'{}'::jsonb) FROM (SELECT reason,count(*) n FROM crawl.discovery_pool WHERE reason<>'' GROUP BY reason ORDER BY n DESC LIMIT 20) x)) AS stats
 FROM pool CROSS JOIN docs CROSS JOIN origins CROSS JOIN jobs CROSS JOIN crawl.capacity c CROSS JOIN crawl.http_budget b CROSS JOIN crawl.discovery_budget db
 WHERE c.singleton AND b.singleton AND db.singleton
 ), public_snapshot AS (
 INSERT INTO project.discovery_snapshot(singleton,candidates,published_sites,sampled_at)
 SELECT true,(stats->>'candidates')::bigint,(stats->>'published_sites')::bigint,stamp FROM snap
 ON CONFLICT(singleton) DO UPDATE SET candidates=excluded.candidates,published_sites=excluded.published_sites,sampled_at=excluded.sampled_at
 ), private_snapshot AS (
 INSERT INTO project.index_funnel(singleton,sampled_at,stats) SELECT true,stamp,stats FROM snap
 ON CONFLICT(singleton) DO UPDATE SET sampled_at=excluded.sampled_at,stats=excluded.stats
 )
 INSERT INTO project.index_funnel_hourly(hour,sampled_at,stats)
 SELECT date_trunc('hour',stamp),stamp,stats FROM snap
 ON CONFLICT(hour) DO UPDATE SET sampled_at=excluded.sampled_at,stats=excluded.stats
$$;
REVOKE ALL ON FUNCTION project.refresh_discovery_snapshot() FROM PUBLIC;

-- Retry a bounded subset with the alternate HTTPS hostname; preserve attempts.
WITH retry AS MATERIALIZED (
 SELECT host FROM crawl.discovery_pool WHERE state='retry' AND attempts=1 AND reason IN ('network','http_unavailable','robots_unavailable')
 AND preferred_origin='https://'||host AND checked_at<clock_timestamp()-interval '10 minutes'
 ORDER BY checked_at,host LIMIT 1000 FOR UPDATE SKIP LOCKED
)
UPDATE crawl.discovery_pool p SET preferred_origin='https://www.'||p.host,next_probe_at=least(next_probe_at,clock_timestamp())
FROM retry r WHERE p.host=r.host;
COMMIT;
