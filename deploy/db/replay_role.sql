BEGIN;
CREATE ROLE oly_index_replay NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_index_replay;
GRANT SELECT(id,allowed,index_approved,policy_version) ON crawl.origins TO oly_index_replay;
GRANT SELECT(id,origin_id,allowed,crawl_hidden,policy_version,latest_revision_id) ON corpus.documents TO oly_index_replay;
GRANT SELECT(id,document_id,policy_version,origin_policy_version) ON corpus.revisions TO oly_index_replay;
GRANT SELECT ON corpus.index_outbox TO oly_index_replay;
GRANT INSERT(revision_id),UPDATE(attempts,due_at,lease_token,lease_until) ON corpus.index_outbox TO oly_index_replay;
-- No DELETE, no content, publication clock, pointer or policy write grants.
COMMIT;
