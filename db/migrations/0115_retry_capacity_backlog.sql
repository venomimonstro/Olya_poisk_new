BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='20s';
-- Bring forward a bounded batch of candidates that had already passed content
-- checks but could not enter the previously saturated frontier. Re-probe as
-- usual; no bypass, no imported source or counter manipulation.
WITH due AS MATERIALIZED (
 SELECT host FROM crawl.discovery_pool
 WHERE state='retry' AND reason='capacity' AND attempts<3
 AND checked_at<clock_timestamp()-interval '10 minutes'
 AND next_probe_at>clock_timestamp()
 ORDER BY checked_at,host LIMIT 2000 FOR UPDATE SKIP LOCKED
)
UPDATE crawl.discovery_pool p SET next_probe_at=clock_timestamp()
FROM due WHERE p.host=due.host AND p.state='retry' AND p.reason='capacity';
COMMIT;
