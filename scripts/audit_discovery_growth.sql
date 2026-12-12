\set ON_ERROR_STOP on
\pset pager off
BEGIN READ ONLY;
SET LOCAL statement_timeout='20s';
SELECT c.max_pending,c.max_retained,count(*) FILTER(WHERE j.state IN ('queued','leased')) AS pending,count(*) AS retained,
 c.max_pending-count(*) FILTER(WHERE j.state IN ('queued','leased')) AS free_pending
 FROM crawl.capacity c CROSS JOIN crawl.jobs j WHERE c.singleton GROUP BY c.max_pending,c.max_retained;
SELECT state,reason,count(*) FROM crawl.discovery_pool WHERE checked_at>=clock_timestamp()-interval '1 hour' GROUP BY 1,2 ORDER BY 3 DESC;
SELECT count(*) FILTER(WHERE state IN ('pending','retry') AND next_probe_at<=clock_timestamp() AND attempts<3) AS due_candidates,
 count(*) FILTER(WHERE state='retry' AND reason='capacity') AS waiting_capacity,
 count(*) FILTER(WHERE state='probing') AS active_probes,
 count(*) FILTER(WHERE state='admitted' AND checked_at>=clock_timestamp()-interval '1 hour') AS admitted_last_hour,
 count(*) FILTER(WHERE state='admitted' AND checked_at>=clock_timestamp()-interval '24 hours') AS admitted_last_day
 FROM crawl.discovery_pool;
SELECT budget_day,reserved_count,daily_limit,discovery_reserve FROM crawl.http_budget;
SELECT * FROM crawl.discovery_budget;
COMMIT;
