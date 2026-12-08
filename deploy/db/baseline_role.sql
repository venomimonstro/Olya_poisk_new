-- Optional offline staging diagnostics; provision a separate login/role mapping.
BEGIN;
CREATE ROLE oly_baseline NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_baseline;
GRANT SELECT(id,allowed,index_approved,policy_version,discovery_limit) ON crawl.origins TO oly_baseline;
GRANT SELECT(id,origin_id,state,due_at,lease_until,sitemap_depth) ON crawl.jobs TO oly_baseline;
GRANT SELECT(max_pending,max_per_origin,max_retained,singleton) ON crawl.capacity TO oly_baseline;
GRANT SELECT(budget_day,reserved_count,daily_limit,singleton) ON crawl.http_budget TO oly_baseline;
GRANT SELECT(id,origin_id,allowed,crawl_hidden,policy_version,published_revision_id) ON corpus.documents TO oly_baseline;
GRANT SELECT(id,document_id,indexed_at,policy_version,origin_policy_version) ON corpus.revisions TO oly_baseline;
GRANT SELECT(revision_id,created_at,due_at,lease_until) ON corpus.index_outbox TO oly_baseline;
-- No access to raw URL, content, credentials, identity/analytics data or writes.
COMMIT;
