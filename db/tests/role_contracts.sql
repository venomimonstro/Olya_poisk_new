-- Staging verification after role bootstrap and credential provisioning.
-- Read-only privilege checks; not a substitute for real negative query tests.
BEGIN READ ONLY;
DO $$
DECLARE r text;
BEGIN
 FOREACH r IN ARRAY ARRAY['oly_search','oly_worker','oly_crawl','oly_metrics','oly_metrics_retention','oly_business_reader']
 LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=r AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication) THEN
   RAISE EXCEPTION 'missing or elevated runtime role: %',r;
  END IF;
  IF EXISTS(SELECT 1 FROM pg_auth_members m JOIN pg_roles u ON u.oid=m.member WHERE u.rolname=r) THEN
   RAISE EXCEPTION 'unexpected role membership: %',r;
  END IF;
  IF has_schema_privilege(r,'public','CREATE') THEN RAISE EXCEPTION 'public schema write: %',r; END IF;
 END LOOP;
 IF has_any_column_privilege('oly_search','corpus.contents','SELECT') OR has_any_column_privilege('oly_search','identity.accounts','SELECT') THEN RAISE EXCEPTION 'search reads private data'; END IF;
 IF has_any_column_privilege('oly_worker','corpus.contents','INSERT') OR has_any_column_privilege('oly_worker','identity.accounts','SELECT') THEN RAISE EXCEPTION 'worker excessive grants'; END IF;
 IF has_column_privilege('oly_crawl','crawl.origins','allowed','UPDATE') OR has_column_privilege('oly_crawl','crawl.origins','index_approved','UPDATE') THEN RAISE EXCEPTION 'crawler can approve origins'; END IF;
 IF has_any_column_privilege('oly_metrics','workspace.properties','SELECT') OR has_any_column_privilege('oly_metrics','analytics.keys','UPDATE') THEN RAISE EXCEPTION 'collector excessive grants'; END IF;
 IF has_any_column_privilege('oly_business_reader','business.sources','SELECT') THEN RAISE EXCEPTION 'business reader sees raw sources'; END IF;
 IF NOT has_table_privilege('oly_business_reader','business.visible_branches','SELECT') THEN RAISE EXCEPTION 'business read view missing'; END IF;
END $$;
ROLLBACK;
