BEGIN;
ALTER TABLE crawl.jobs ADD COLUMN refresh_interval_seconds integer NOT NULL DEFAULT 2592000
 CHECK(refresh_interval_seconds BETWEEN 86400 AND 15552000);
CREATE INDEX jobs_pending_capacity ON crawl.jobs(origin_id) WHERE state IN ('queued','leased');
COMMIT;
