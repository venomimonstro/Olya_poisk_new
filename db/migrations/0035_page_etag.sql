BEGIN;
-- v1 binds validators to the fixed OLYBot anonymous gzip HTTP profile.
-- Any future change to that profile or extraction semantics must invalidate
-- these values before using a different representation.
ALTER TABLE crawl.jobs ADD COLUMN etag_v1 text NOT NULL DEFAULT '' CHECK(octet_length(etag_v1)<=512),
 ADD COLUMN etag_revision_id bigint CHECK(etag_revision_id>0),
 ADD COLUMN etag_full_at timestamptz;
ALTER TABLE crawl.jobs ADD CHECK(
 (etag_v1='' AND etag_revision_id IS NULL AND etag_full_at IS NULL)
 OR (sitemap_depth=0 AND etag_v1<>'' AND etag_revision_id IS NOT NULL AND etag_full_at IS NOT NULL));
COMMIT;
