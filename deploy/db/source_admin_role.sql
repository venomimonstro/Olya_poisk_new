BEGIN;
CREATE ROLE oly_source_admin NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl TO oly_source_admin;
GRANT SELECT(id,origin,allowed,index_approved,policy_version,discovery_limit) ON crawl.origins TO oly_source_admin;
GRANT SELECT ON crawl.source_audit TO oly_source_admin;
GRANT EXECUTE ON FUNCTION crawl.register_source(text,text),crawl.set_source_policy(bigint,bigint,boolean,integer,text) TO oly_source_admin;
-- Never grant membership in oly_source_gate or direct UPDATE.
COMMIT;
