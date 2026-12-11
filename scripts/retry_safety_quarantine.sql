\set ON_ERROR_STOP on
-- Run as database operator after deploy. Retries at most 20 current-policy
-- candidate origins; each call independently evaluates the persisted evidence.
SET statement_timeout='90s';
SELECT crawl.quarantine_quality_origin(id,policy_version) AS quarantined
FROM (SELECT DISTINCT o.id,o.policy_version FROM crawl.origins o JOIN crawl.jobs j ON j.origin_id=o.id
 WHERE o.allowed AND o.index_approved AND j.policy_version=o.policy_version AND j.quality_rejected_at>=statement_timestamp()-interval '7 days'
 AND j.quality_reason IN ('adult_media','restricted_offer','unsafe_commercial','doorway_spam','parked_domain') ORDER BY o.id LIMIT 20) candidates;
