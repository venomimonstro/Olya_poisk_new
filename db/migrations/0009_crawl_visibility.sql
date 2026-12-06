BEGIN;
-- Crawl visibility is independent of administrator permission. A fresh,
-- independently approved HTTP 200 may clear crawl_hidden, never allowed=false.
ALTER TABLE corpus.documents ADD COLUMN crawl_hidden boolean NOT NULL DEFAULT false,
 ADD COLUMN last_checked_at timestamptz,
 ADD CONSTRAINT crawl_hidden_unpublished CHECK(NOT crawl_hidden OR published_revision_id IS NULL);
CREATE INDEX jobs_refresh_due ON crawl.jobs(due_at,origin_id,id) WHERE state='done';
COMMIT;
