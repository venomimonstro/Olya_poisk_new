\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='15s';
SELECT reason,count(*) AS hosts FROM crawl.blocked_hosts GROUP BY reason ORDER BY hosts DESC;
SELECT quality_reason,count(*) AS pages,count(DISTINCT origin_id) AS origins FROM crawl.jobs WHERE quality_reason<>'' GROUP BY quality_reason ORDER BY pages DESC;
SELECT count(*) AS blocked_but_admitted FROM crawl.origins WHERE (allowed OR index_approved) AND crawl.host_blocked(origin);
COMMIT;
