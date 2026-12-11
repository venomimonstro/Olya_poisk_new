\pset pager off
\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL idle_in_transaction_session_timeout='15s';
SET LOCAL statement_timeout='15s';
SELECT after_document,collected,cycles,last_run FROM crawl.discovery_cursor WHERE singleton;
SELECT count(*) AS pending_candidates,count(*) FILTER(WHERE referral_groups>=2) AS multiple_referral_groups FROM crawl.discovery_pending;
SELECT host,referral_groups,last_seen FROM crawl.discovery_pending ORDER BY referral_groups DESC,last_seen DESC,host LIMIT 20;
COMMIT;
