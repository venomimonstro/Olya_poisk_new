BEGIN;
-- Durable due calendar: no duplicate due timestamp column and no in-memory
-- ownership. Existing exact row state and timestamp remain authoritative.
-- Build these indexes in a reviewed stopped-writer migration window.
CREATE INDEX jobs_queued_origin_due_v2 ON crawl.jobs(origin_id,due_at,id) WHERE state='queued' AND attempts<5;
CREATE INDEX jobs_done_origin_due_v2 ON crawl.jobs(origin_id,due_at,id) WHERE state='done';
CREATE INDEX origins_approved_due_v2 ON crawl.origins(next_allowed_at,id) WHERE allowed AND index_approved;
COMMIT;
