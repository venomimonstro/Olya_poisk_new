-- Explicit bootstrap, AFTER migrations 0001..0011.
-- Run only as the trusted database provisioner in a fresh OLY database.
-- Fails if either role already exists; review existing roles manually.
-- Login is deliberately disabled until credentials are provisioned separately.
BEGIN;
CREATE ROLE oly_search NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
CREATE ROLE oly_api_search NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
CREATE ROLE oly_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_search,oly_api_search,oly_worker;

-- Search publication snapshots and events, no access to compressed body.
GRANT SELECT(id,origin_id,allowed,crawl_hidden,policy_version,published_revision_id)
 ON corpus.documents TO oly_search,oly_api_search;
GRANT SELECT(id,document_id,policy_version,origin_policy_version)
 ON corpus.revisions TO oly_search,oly_api_search;
GRANT SELECT(id,allowed,index_approved,policy_version) ON crawl.origins TO oly_search,oly_api_search;
GRANT SELECT ON corpus.publication_clock,corpus.publication_events TO oly_search,oly_api_search;
GRANT EXECUTE ON FUNCTION corpus.search_quality(bigint[]),corpus.search_duplicate_signals(bigint[]) TO oly_search;

-- Maintenance and index writer only. No account, billing, property, secrets,
-- origin admission, admin policy or content insertion privilege.
GRANT SELECT ON crawl.origins,crawl.jobs,crawl.capacity TO oly_worker;
-- PostgreSQL row-level locking requires UPDATE privilege on at least one
-- column. These grants are deliberately narrow; verify against live PG.
GRANT UPDATE(http_next_at) ON crawl.origins TO oly_worker;
GRANT UPDATE(singleton) ON crawl.capacity TO oly_worker;
GRANT UPDATE(state,lease_token,lease_until,due_at,attempts,robots_permitted,page_permitted,etag_v1,etag_revision_id,etag_full_at)
 ON crawl.jobs TO oly_worker;
GRANT SELECT ON corpus.documents,corpus.revisions,corpus.contents,
 corpus.index_outbox,corpus.publication_clock,corpus.publication_events TO oly_worker;
GRANT SELECT ON corpus.current_link_evidence TO oly_worker;
GRANT UPDATE(published_revision_id) ON corpus.documents TO oly_worker;
GRANT UPDATE(indexed_at) ON corpus.revisions TO oly_worker;
GRANT INSERT(revision_id),UPDATE(lease_token,lease_until,attempts,due_at),DELETE ON corpus.index_outbox TO oly_worker;
GRANT UPDATE(version) ON corpus.publication_clock TO oly_worker;
GRANT INSERT(version,document_id,revision_id) ON corpus.publication_events TO oly_worker;

-- Database CONNECT, pg_hba.conf SCRAM/TLS, passwords and separate DB owners
-- are provisioned outside this file. No runtime membership in owner roles.
GRANT EXECUTE ON FUNCTION corpus.find_products(text,text,integer) TO oly_search;
GRANT EXECUTE ON FUNCTION corpus.web_vocabulary_titles() TO oly_search;
COMMIT;
