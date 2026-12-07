BEGIN;
CREATE ROLE oly_index_reconcile NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_index_reconcile;
GRANT SELECT(id,allowed,index_approved,policy_version) ON crawl.origins TO oly_index_reconcile;
GRANT SELECT(id,origin_id,url,allowed,crawl_hidden,policy_version,latest_revision_id,published_revision_id) ON corpus.documents TO oly_index_reconcile;
GRANT SELECT(id,document_id,title,snippet,headings,content_hash,revision_hash,policy_version,origin_policy_version,indexed_at) ON corpus.revisions TO oly_index_reconcile;
GRANT SELECT(hash,payload,raw_size) ON corpus.contents TO oly_index_reconcile;
GRANT SELECT(revision_id,lease_until) ON corpus.index_outbox TO oly_index_reconcile;
-- No PostgreSQL INSERT, UPDATE, DELETE, or role memberships.
COMMIT;
