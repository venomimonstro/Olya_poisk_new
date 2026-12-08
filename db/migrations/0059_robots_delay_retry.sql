BEGIN;
ALTER TABLE crawl.origins ADD COLUMN robots_delay_seconds integer NOT NULL DEFAULT 0 CHECK(robots_delay_seconds BETWEEN 0 AND 300),
 ADD COLUMN last_permitted_at timestamptz;
CREATE INDEX jobs_failed_recovery ON crawl.jobs(origin_id,due_at,id) WHERE state='failed' AND attempts=5;
-- Existing installations provision runtime roles separately.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT UPDATE(robots_delay_seconds,last_permitted_at) ON crawl.origins TO oly_crawl';
 END IF;
END $$;
COMMIT;
