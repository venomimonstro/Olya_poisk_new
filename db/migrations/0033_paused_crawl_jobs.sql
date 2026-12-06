BEGIN;
ALTER TABLE crawl.jobs DROP CONSTRAINT jobs_state_check;
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_state_check CHECK(state IN ('queued','leased','done','failed','paused'));
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_paused_clean CHECK(state<>'paused' OR
 (lease_token IS NULL AND lease_until IS NULL AND NOT robots_permitted AND NOT page_permitted AND etag_v1='' AND etag_revision_id IS NULL AND etag_full_at IS NULL));
CREATE INDEX jobs_paused_origin_due ON crawl.jobs(origin_id,due_at,id) WHERE state='paused';
COMMIT;
