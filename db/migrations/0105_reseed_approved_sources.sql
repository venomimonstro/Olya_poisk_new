BEGIN;
-- Refill only missing home jobs of already-approved sources, in bounded batches.
CREATE FUNCTION crawl.refill_approved_roots(p_limit integer DEFAULT 200) RETURNS integer LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cap crawl.capacity%ROWTYPE; room bigint; added integer;
BEGIN
 IF p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 500 THEN RAISE EXCEPTION 'invalid batch'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,30) THEN RETURN 0; END IF;
 SELECT * INTO STRICT cap FROM crawl.capacity WHERE singleton FOR UPDATE;
 SELECT greatest(0,least(cap.max_pending-count(*) FILTER(WHERE state IN ('queued','leased')),cap.max_retained-count(*),p_limit)) INTO room FROM crawl.jobs;
 IF room=0 THEN RETURN 0; END IF;
 WITH candidates AS MATERIALIZED (
 SELECT o.id,o.origin FROM crawl.origins o WHERE o.allowed AND o.index_approved AND NOT crawl.host_blocked(o.origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=o.id)
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=o.id AND NOT d.allowed AND d.url=o.origin||'/')
 ORDER BY o.id LIMIT room FOR UPDATE OF o SKIP LOCKED
 ), seeded AS (
 INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth)
 SELECT id,origin||'/',sha256(convert_to(origin||'/','UTF8')),400,clock_timestamp(),0 FROM candidates ON CONFLICT(origin_id,url_hash) DO NOTHING RETURNING id,origin_id
 ), audited AS (
 INSERT INTO crawl.seed_audit(origin_id,job_id,kind,reason,actor) SELECT origin_id,id,'page','Automatic refill of previously approved sources',session_user FROM seeded
 ) SELECT count(*) INTO added FROM seeded;
 RETURN added;
END $$;
REVOKE ALL ON FUNCTION crawl.refill_approved_roots(integer) FROM PUBLIC;
COMMIT;
