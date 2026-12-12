\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='10s';
DO $verify$
BEGIN
 IF NOT has_table_privilege('oly_source_admin','project.index_funnel','SELECT')
 OR NOT has_table_privilege('oly_source_admin','project.index_funnel_hourly','SELECT')
 OR has_table_privilege('oly_source_admin','project.index_funnel','UPDATE')
 OR has_table_privilege('oly_search','project.index_funnel','SELECT')
 OR NOT has_table_privilege('oly_search','project.public_index_growth','SELECT')
 THEN RAISE EXCEPTION 'index funnel privileges invalid'; END IF;
 IF NOT EXISTS(SELECT 1 FROM project.index_funnel WHERE singleton AND sampled_at>now()-interval '15 minutes') THEN RAISE EXCEPTION 'index funnel snapshot missing or stale';END IF;
 IF NOT EXISTS(SELECT 1 FROM project.index_funnel f JOIN project.discovery_snapshot d USING(singleton)
 WHERE f.sampled_at=d.sampled_at AND (f.stats->>'candidates')::bigint=d.candidates AND (f.stats->>'published_sites')::bigint=d.published_sites
 AND (f.stats->>'sites')::bigint >= (f.stats->>'approved')::bigint
 AND (f.stats->>'approved')::bigint >= d.published_sites
 AND (f.stats->>'stored')::bigint >= (f.stats->>'pages')::bigint
 AND (f.stats->>'candidates')::bigint = (f.stats->>'pending')::bigint+(f.stats->>'retry')::bigint+(f.stats->>'probing')::bigint+(f.stats->>'review')::bigint+(f.stats->>'rejected')::bigint+(f.stats->>'admitted')::bigint)
 THEN RAISE EXCEPTION 'index funnel counters inconsistent';END IF;
END
$verify$;
SELECT sampled_at,stats FROM project.index_funnel WHERE singleton;
COMMIT;
