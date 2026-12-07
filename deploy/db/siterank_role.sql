-- Explicit trusted provisioner bootstrap after migrations through 0041.
-- No login until a dedicated credential is provisioned. No writer access.
BEGIN;
CREATE ROLE oly_siterank NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus TO oly_siterank;
GRANT SELECT ON corpus.siterank_nodes,corpus.current_link_evidence TO oly_siterank;
GRANT SELECT(singleton,version) ON corpus.publication_clock TO oly_siterank;
COMMIT;
