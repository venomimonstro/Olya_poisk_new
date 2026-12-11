\set ON_ERROR_STOP on
-- One bounded transaction; rerun to advance the next batch. Does not approve
-- blocked or previously unapproved origins, does not reset crawl attempts.
BEGIN;
SET LOCAL lock_timeout='3s';
SET LOCAL statement_timeout='30s';
WITH selected AS MATERIALIZED (
 SELECT id,policy_version FROM crawl.origins
 WHERE allowed AND index_approved AND discovery_limit<500
 ORDER BY id LIMIT 200 FOR UPDATE SKIP LOCKED
)
SELECT count(crawl.set_source_policy(id,policy_version,true,500,'Reviewed source: deep discovery quota')) AS expanded FROM selected;
COMMIT;
