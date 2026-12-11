BEGIN;
-- Retained work per origin can exceed the independent pending cap (2000).
-- Global frontier bounds remain unchanged; no existing source policy changes.
ALTER TABLE crawl.origins DROP CONSTRAINT origins_discovery_limit_check;
ALTER TABLE crawl.origins ADD CONSTRAINT origins_discovery_limit_check CHECK(discovery_limit BETWEEN 1 AND 10000);
CREATE OR REPLACE FUNCTION crawl.set_source_policy(p_id bigint,p_expected bigint,p_approved boolean,p_limit integer,p_reason text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old_version bigint;new_version bigint;
BEGIN
 IF p_id IS NULL OR p_expected IS NULL OR p_expected<1 OR p_approved IS NULL OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 10000
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 THEN RAISE EXCEPTION 'invalid source policy'; END IF;
 SELECT policy_version INTO old_version FROM crawl.origins WHERE id=p_id FOR UPDATE;
 IF old_version IS DISTINCT FROM p_expected THEN RAISE EXCEPTION 'source version conflict'; END IF;
 -- A discovery-limit-only edit does not invalidate existing content; a
 -- change of either permission is fenced by the existing origin trigger.
 UPDATE crawl.origins SET allowed=p_approved,index_approved=p_approved,discovery_limit=p_limit
 WHERE id=p_id RETURNING policy_version INTO new_version;
 INSERT INTO crawl.source_audit(origin_id,action,before_version,after_version,allowed,index_approved,discovery_limit,reason,actor)
 VALUES(p_id,'policy',old_version,new_version,p_approved,p_approved,p_limit,btrim(p_reason),session_user);
 RETURN new_version;
END $$;

CREATE OR REPLACE FUNCTION crawl.import_source_batch(p_origins text[],p_reason text,p_approved boolean,p_limit integer)
RETURNS TABLE(origin text,id bigint,created boolean,seed_status text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $batch$
DECLARE cap crawl.capacity%ROWTYPE; room bigint:=0; missing bigint;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_origins IS NULL
 OR cardinality(p_origins) NOT BETWEEN 1 AND 10000 OR array_ndims(p_origins)<>1
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 OR p_approved IS NULL OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 10000
 OR EXISTS(SELECT 1 FROM unnest(p_origins) AS x(v) WHERE v IS NULL OR octet_length(v)>512 OR v !~ '^https?://[a-z0-9.-]+$')
 OR (SELECT count(DISTINCT v) FROM unnest(p_origins) AS x(v))<>cardinality(p_origins)
 THEN RAISE EXCEPTION 'invalid import'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 SELECT count(*) INTO missing FROM unnest(p_origins) AS x(v)
 WHERE NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin=x.v);
 IF (SELECT count(*) FROM crawl.origins)+missing>100000 THEN RAISE EXCEPTION 'source capacity reached'; END IF;
 IF p_approved AND missing>0 THEN
  SELECT * INTO cap FROM crawl.capacity WHERE singleton FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
  SELECT greatest(0,least(cap.max_pending-count(*) FILTER(WHERE j.state IN ('queued','leased')),cap.max_retained-count(*))) INTO room FROM crawl.jobs j;
 END IF;
 RETURN QUERY
 WITH input AS MATERIALIZED(SELECT v,pos FROM unnest(p_origins) WITH ORDINALITY AS x(v,pos)),
 added AS (
  INSERT INTO crawl.origins(origin,allowed,index_approved,discovery_limit,policy_version)
  SELECT i.v,p_approved AND NOT crawl.host_blocked(i.v),p_approved AND NOT crawl.host_blocked(i.v),CASE WHEN p_approved AND NOT crawl.host_blocked(i.v) THEN p_limit ELSE 50 END,CASE WHEN p_approved AND NOT crawl.host_blocked(i.v) THEN 2 ELSE 1 END
  FROM input i WHERE NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin=i.v)
  ORDER BY i.pos ON CONFLICT ON CONSTRAINT origins_origin_key DO NOTHING RETURNING crawl.origins.id AS oid,crawl.origins.origin AS u,crawl.origins.allowed AS permitted
 ), registration_audit AS (
  INSERT INTO crawl.source_audit(origin_id,action,after_version,allowed,index_approved,discovery_limit,reason,actor)
  SELECT a.oid,'register',1,false,false,50,btrim(p_reason),session_user FROM added a
 ), approval_audit AS (
  INSERT INTO crawl.source_audit(origin_id,action,before_version,after_version,allowed,index_approved,discovery_limit,reason,actor)
  SELECT a.oid,'policy',1,2,true,true,p_limit,btrim(p_reason),session_user FROM added a WHERE a.permitted
 ), seeded AS (
  INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth)
  SELECT a.oid,a.u||'/',sha256(convert_to(a.u||'/','UTF8')),400,clock_timestamp(),0
  FROM added a JOIN input i ON i.v=a.u WHERE a.permitted ORDER BY i.pos LIMIT room
  RETURNING crawl.jobs.id AS jid,crawl.jobs.origin_id AS oid
 ), seed_audit AS (
  INSERT INTO crawl.seed_audit(origin_id,job_id,kind,reason,actor)
  SELECT s.oid,s.jid,'page',btrim(p_reason),session_user FROM seeded s
 )
 SELECT i.v,coalesce(a.oid,o.id),a.oid IS NOT NULL,
 CASE WHEN a.oid IS NULL THEN 'existing' WHEN p_approved AND NOT a.permitted THEN 'blocked' WHEN NOT p_approved THEN 'registered' WHEN s.jid IS NOT NULL THEN 'queued' ELSE 'capacity' END
 FROM input i LEFT JOIN added a ON a.u=i.v LEFT JOIN crawl.origins o ON o.origin=i.v LEFT JOIN seeded s ON s.oid=a.oid
 ORDER BY i.pos;
END
$batch$;


COMMIT;
