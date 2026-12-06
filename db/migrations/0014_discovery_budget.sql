BEGIN;
ALTER TABLE crawl.origins ADD COLUMN discovery_limit integer NOT NULL DEFAULT 50
 CHECK(discovery_limit BETWEEN 1 AND 2000);
-- Separate total retained jobs from the pending cap.
ALTER TABLE crawl.capacity ADD COLUMN max_retained integer NOT NULL DEFAULT 1000000
 CHECK(max_retained BETWEEN 1 AND 3000000);
COMMIT;
