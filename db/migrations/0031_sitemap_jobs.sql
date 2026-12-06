BEGIN;
ALTER TABLE crawl.jobs ADD COLUMN sitemap_depth smallint NOT NULL DEFAULT 0 CHECK(sitemap_depth BETWEEN 0 AND 3);
ALTER TABLE crawl.jobs ADD COLUMN sitemap_entries integer CHECK(sitemap_entries BETWEEN 0 AND 50000),
 ADD COLUMN sitemap_partial boolean,
 ADD COLUMN sitemap_checked_at timestamptz;
ALTER TABLE crawl.jobs ADD CHECK(sitemap_depth>0 OR (sitemap_entries IS NULL AND sitemap_partial IS NULL AND sitemap_checked_at IS NULL));
CREATE INDEX jobs_sitemap_origin ON crawl.jobs(origin_id,id) WHERE sitemap_depth>0;
COMMIT;
