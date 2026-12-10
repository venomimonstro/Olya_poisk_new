-- Run after all migrations and runtime_roles.sql; create a dedicated role.
-- The fetch agent never receives these credentials.
BEGIN;
CREATE ROLE oly_crawl NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_crawl;
GRANT SELECT ON crawl.origins,crawl.jobs,crawl.http_budget TO oly_crawl;
GRANT UPDATE(active_until,next_allowed_at,generation,http_next_at,robots_delay_seconds,last_permitted_at) ON crawl.origins TO oly_crawl;
GRANT UPDATE(state,generation,lease_token,lease_until,policy_version,attempts,robots_permitted,page_permitted,due_at,refresh_interval_seconds,sitemap_entries,sitemap_partial,sitemap_checked_at,etag_v1,etag_revision_id,etag_full_at) ON crawl.jobs TO oly_crawl;
GRANT UPDATE(quality_reason,quality_rejected_at) ON crawl.jobs TO oly_crawl;
GRANT UPDATE(budget_day,reserved_count,next_at) ON crawl.http_budget TO oly_crawl;
GRANT SELECT ON corpus.documents,corpus.revisions,corpus.contents,corpus.index_outbox,corpus.publication_clock TO oly_crawl;
GRANT INSERT(origin_id,url,url_hash,allowed) ON corpus.documents TO oly_crawl;
GRANT UPDATE(latest_revision_id,published_revision_id,crawl_hidden,policy_version,last_checked_at) ON corpus.documents TO oly_crawl;
GRANT INSERT(document_id,content_hash,revision_hash,policy_version,origin_policy_version,title,description,snippet,headings,cms,cms_confidence,schema_types,product_key,heading_profile,profile_version,page_kind,script_group,quality_flags,token_count,simhash,canonical_hash,structured_facts) ON corpus.revisions TO oly_crawl;
GRANT INSERT(hash,codec,raw_size,payload) ON corpus.contents TO oly_crawl;
GRANT INSERT(revision_id) ON corpus.index_outbox TO oly_crawl;
GRANT SELECT,INSERT,UPDATE ON corpus.link_observations TO oly_crawl;
GRANT USAGE ON SEQUENCE corpus.documents_id_seq,corpus.revisions_id_seq TO oly_crawl;
GRANT UPDATE(version) ON corpus.publication_clock TO oly_crawl;
GRANT INSERT(version,document_id,revision_id) ON corpus.publication_events TO oly_crawl;
GRANT SELECT,INSERT,UPDATE ON crawl.robots_cache TO oly_crawl;
GRANT SELECT ON crawl.capacity TO oly_crawl;
GRANT UPDATE(singleton) ON crawl.capacity TO oly_crawl;
GRANT INSERT(origin_id,url,url_hash,priority,due_at,sitemap_depth) ON crawl.jobs TO oly_crawl;
GRANT USAGE ON SEQUENCE crawl.jobs_id_seq TO oly_crawl;
GRANT SELECT,INSERT,UPDATE ON crawl.page_prediction,crawl.origin_prediction TO oly_crawl;
GRANT SELECT,INSERT,UPDATE,DELETE ON crawl.product_offers TO oly_crawl;
COMMIT;
