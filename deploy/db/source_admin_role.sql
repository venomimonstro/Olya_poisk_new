BEGIN;
CREATE ROLE oly_source_admin NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl TO oly_source_admin;
GRANT SELECT(id,origin,allowed,index_approved,policy_version,discovery_limit) ON crawl.origins TO oly_source_admin;
GRANT SELECT ON crawl.source_audit TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.register_source(text,text),crawl.set_source_policy(bigint,bigint,boolean,integer,text) TO oly_source_admin;
-- Never grant membership in oly_source_gate or direct UPDATE.
GRANT USAGE ON SCHEMA workspace TO oly_source_admin;
GRANT EXECUTE ON FUNCTION workspace.pending_source_reviews(bigint,integer),workspace.decide_source_review(bigint,text,text) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.import_sources(text[],text),crawl.source_queue(bigint),crawl.seed_source(bigint,bigint,text,text,text) TO oly_source_admin;
GRANT SELECT ON crawl.seed_audit TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.import_archive(bigint,bigint,text,text,jsonb,text),crawl.withdraw_archive(bigint,bigint,text,text) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.import_source_batch(text[],text,boolean,integer) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.site_passport(bigint) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.source_quality_rejections(bigint) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.source_structured_facts(bigint) TO oly_source_admin;
COMMIT;
