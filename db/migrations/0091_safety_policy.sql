BEGIN;
-- A local operator-reviewed host denylist, not a copy of any legal registry.
CREATE TABLE crawl.blocked_hosts(
 host text PRIMARY KEY CHECK(octet_length(host) BETWEEN 3 AND 253 AND host ~ '^[a-z0-9][a-z0-9.-]*[a-z0-9]$' AND position('.' IN host)>0),
 reason text NOT NULL CHECK(octet_length(btrim(reason)) BETWEEN 1 AND 1024),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 actor text NOT NULL DEFAULT session_user
);
REVOKE ALL ON crawl.blocked_hosts FROM PUBLIC;
CREATE FUNCTION crawl.host_blocked(p_origin text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM crawl.blocked_hosts b WHERE b.host=regexp_replace(split_part(split_part(lower(p_origin),'://',2),'/',1),'^www[.]',''))
$$;
REVOKE ALL ON FUNCTION crawl.host_blocked(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION crawl.host_blocked(text) TO oly_source_gate;
CREATE FUNCTION crawl.guard_blocked_origin() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.allowed OR NEW.index_approved) AND crawl.host_blocked(NEW.origin) THEN
  RAISE EXCEPTION 'source blocked by local safety policy';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION crawl.guard_blocked_origin() FROM PUBLIC;
CREATE TRIGGER origin_safety_guard BEFORE INSERT OR UPDATE OF origin,allowed,index_approved ON crawl.origins
 FOR EACH ROW EXECUTE FUNCTION crawl.guard_blocked_origin();

-- Root-only mutation. Serialize registrations and source policy writes;
-- existing publication barriers invalidate prior revisions. Removal of a
-- denylist entry never automatically approves an origin.
CREATE FUNCTION crawl.block_source_host(p_host text,p_reason text) RETURNS bigint
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o record; n bigint:=0; h text;
BEGIN
 h:=regexp_replace(lower(btrim(p_host)),'^www[.]','');
 IF h IS NULL OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid host decision'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 LOCK TABLE crawl.origins IN SHARE ROW EXCLUSIVE MODE;
 INSERT INTO crawl.blocked_hosts(host,reason) VALUES(h,btrim(p_reason)) ON CONFLICT(host) DO NOTHING;
 FOR o IN SELECT id,policy_version,discovery_limit FROM crawl.origins
  WHERE (allowed OR index_approved) AND crawl.host_blocked(origin) ORDER BY id
 LOOP
  PERFORM crawl.set_source_policy(o.id,o.policy_version,false,o.discovery_limit,p_reason);
  n:=n+1;
 END LOOP;
 RETURN n;
END $$;
REVOKE ALL ON FUNCTION crawl.block_source_host(text,text) FROM PUBLIC;
ALTER TABLE crawl.jobs DROP CONSTRAINT jobs_quality_reason_check;
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_quality_reason_check CHECK(quality_reason IN ('','parked_domain','soft_404','placeholder','restricted_offer'));

CREATE OR REPLACE FUNCTION crawl.import_source_batch(p_origins text[],p_reason text,p_approved boolean,p_limit integer)
RETURNS TABLE(origin text,id bigint,created boolean,seed_status text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $batch$
DECLARE cap crawl.capacity%ROWTYPE; room bigint:=0; missing bigint;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_origins IS NULL
 OR cardinality(p_origins) NOT BETWEEN 1 AND 10000 OR array_ndims(p_origins)<>1
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 OR p_approved IS NULL OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 2000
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
