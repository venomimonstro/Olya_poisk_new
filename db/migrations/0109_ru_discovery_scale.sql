BEGIN;
-- Expand registry; no automatic admission from domain lists. Four distinct leased probes, shared HTTP budget unchanged.
CREATE OR REPLACE FUNCTION crawl.register_source(p_origin text,p_reason text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v_id bigint;
BEGIN
 IF p_origin IS NULL OR octet_length(p_origin)>512 OR p_origin !~ '^https?://[a-z0-9.-]+$'
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 THEN RAISE EXCEPTION 'invalid source'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 IF (SELECT count(*) FROM crawl.origins)>=1200000 THEN RAISE EXCEPTION 'source capacity reached'; END IF;
 INSERT INTO crawl.origins(origin) VALUES(p_origin) RETURNING id INTO v_id;
 INSERT INTO crawl.source_audit(origin_id,action,after_version,allowed,index_approved,discovery_limit,reason,actor)
 VALUES(v_id,'register',1,false,false,50,btrim(p_reason),session_user);
 RETURN v_id;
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
 IF (SELECT count(*) FROM crawl.origins)+missing>1200000 THEN RAISE EXCEPTION 'source capacity reached'; END IF;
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




CREATE OR REPLACE FUNCTION crawl.claim_ru_probe(p_token text) RETURNS TABLE(host text,origin text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $claim$
BEGIN
 IF p_token IS NULL OR p_token !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid probe token'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,103) THEN RETURN; END IF;
 UPDATE crawl.discovery_pool p SET state=CASE WHEN attempts>=3 THEN 'review' ELSE 'retry' END,reason='probe_expired',probe_token=NULL,probe_until=NULL,next_probe_at=clock_timestamp()+interval '1 day'
 WHERE p.host IN (SELECT v.host FROM crawl.discovery_pool v WHERE v.state='probing' AND v.probe_until<=clock_timestamp() ORDER BY v.probe_until LIMIT 20 FOR UPDATE SKIP LOCKED);
 IF (SELECT count(*) FROM crawl.discovery_pool p WHERE p.state='probing')>=4 THEN RETURN; END IF;
 IF NOT EXISTS(SELECT 1 FROM crawl.http_budget b CROSS JOIN crawl.discovery_budget d WHERE b.singleton AND d.singleton
  AND b.budget_day<=(clock_timestamp() AT TIME ZONE 'UTC')::date AND d.budget_day<=(clock_timestamp() AT TIME ZONE 'UTC')::date
  AND (CASE WHEN b.budget_day=(clock_timestamp() AT TIME ZONE 'UTC')::date THEN b.reserved_count ELSE 0 END)+3<=b.daily_limit
  AND (CASE WHEN d.budget_day=(clock_timestamp() AT TIME ZONE 'UTC')::date THEN d.reserved ELSE 0 END)+3<=least(greatest(900,b.discovery_reserve),greatest(1,b.daily_limit/10))) THEN RETURN; END IF;
 RETURN QUERY WITH chosen AS (
 SELECT p.host FROM crawl.discovery_pool p
 WHERE p.state IN ('pending','retry') AND p.attempts<3 AND p.next_probe_at<=clock_timestamp() AND (cardinality(p.ref_groups)>=2 OR p.cc_release='2026-sep-oct-nov')
 AND (p.cc_release='2026-sep-oct-nov' OR p.last_seen>clock_timestamp()-interval '30 days') AND crawl.ru_discovery_host(p.preferred_origin)=p.host
 AND NOT crawl.host_blocked(p.preferred_origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host))
 AND (p.cc_release='2026-sep-oct-nov' OR (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h)
 AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))>=2)
 ORDER BY p.next_probe_at,p.host LIMIT 1 FOR UPDATE OF p SKIP LOCKED
 ) UPDATE crawl.discovery_pool p SET state='probing',attempts=p.attempts+1,probe_requests=0,probe_token=p_token,probe_until=clock_timestamp()+interval '90 seconds'
 FROM chosen c WHERE p.host=c.host RETURNING p.host,p.preferred_origin;
END
$claim$;

CREATE OR REPLACE FUNCTION crawl.finish_ru_probe(p_host text,p_token text,p_reason text,p_home bytea,p_inner bytea,p_delay integer) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $finish$
DECLARE p crawl.discovery_pool%ROWTYPE; imported record; admitted_id bigint; decision text; detail text; cap crawl.capacity%ROWTYPE;
BEGIN
 IF p_reason IS NULL OR p_reason NOT IN ('pass','budget','network','robots_unavailable','robots_denied','noindex','http_unavailable','invalid_html','weak_content','non_russian_content','duplicate_content','no_inner_page','adult_media','restricted_offer','unsafe_commercial','doorway_spam','parked_domain','soft_404','placeholder') OR p_delay IS NULL OR p_delay NOT BETWEEN 0 AND 604800 THEN RAISE EXCEPTION 'invalid probe result'; END IF;
 -- Same registration/admission lock order as ordinary source import.
 IF p_reason='pass' THEN PERFORM pg_advisory_xact_lock(187823106,30); END IF;
 SELECT * INTO p FROM crawl.discovery_pool WHERE host=p_host FOR UPDATE;
 IF NOT FOUND OR p.state<>'probing' OR p.probe_token IS DISTINCT FROM p_token OR p.probe_until<=clock_timestamp() THEN RETURN 'stale'; END IF;
 detail:=p_reason;
 IF crawl.host_blocked(p.preferred_origin) THEN decision:='rejected';detail:='local_stoplist';
 ELSIF EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host)) THEN decision:='review';detail:='existing_policy_preserved';
 ELSIF p_reason='pass' THEN
  IF p.probe_requests<>3 OR p_home IS NULL OR p_inner IS NULL OR octet_length(p_home)<>32 OR octet_length(p_inner)<>32 OR p_home=p_inner THEN RAISE EXCEPTION 'incomplete probe evidence'; END IF;
  IF p.cc_release IS DISTINCT FROM '2026-sep-oct-nov' AND (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h) AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))<2 THEN decision:='review';detail:='referral_policy_changed';
  ELSIF EXISTS(SELECT 1 FROM corpus.revisions r WHERE r.content_hash IN (p_home,p_inner) LIMIT 1)
   OR EXISTS(SELECT 1 FROM crawl.discovery_pool q WHERE q.state='admitted' AND (q.home_hash IN (p_home,p_inner) OR q.inner_hash IN (p_home,p_inner))) THEN decision:='review';detail:='duplicate_content';
  ELSE
   SELECT * INTO STRICT cap FROM crawl.capacity WHERE singleton FOR UPDATE;
   IF (SELECT count(*) FROM crawl.origins)>=1200000 OR (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending THEN decision:='retry';detail:='capacity';
   ELSE
    SELECT * INTO STRICT imported FROM crawl.import_source_batch(ARRAY[p.preferred_origin],CASE WHEN p.cc_release='2026-sep-oct-nov' THEN 'SmartDiscovery / Common Crawl 2026-sep-oct-nov: robots + two distinct quality-checked Cyrillic pages; quota 20' ELSE 'SmartDiscovery: robots + two distinct quality-checked Cyrillic pages; quota 20' END,true,20);
    IF imported.created AND imported.seed_status='queued' THEN decision:='admitted';admitted_id:=imported.id;
    ELSE RAISE EXCEPTION 'probe admission not queued'; END IF;
   END IF;
  END IF;
 ELSIF p_reason IN ('adult_media','restricted_offer','unsafe_commercial','doorway_spam','parked_domain','soft_404','placeholder','robots_denied','noindex') THEN decision:='rejected';
 ELSIF p_reason IN ('budget','network','robots_unavailable','http_unavailable') AND (p.attempts<3 OR p_reason='budget') THEN decision:='retry';
 ELSE decision:='review'; END IF;
 UPDATE crawl.discovery_pool SET state=decision,reason=detail,checked_at=clock_timestamp(),probe_token=NULL,probe_until=NULL,
 next_probe_at=clock_timestamp()+greatest(86400,p_delay)*interval '1 second',
 attempts=CASE WHEN detail IN ('budget','capacity') THEN greatest(0,attempts-1) ELSE attempts END,
 approved_origin_id=admitted_id,
 home_hash=CASE WHEN decision='admitted' THEN p_home ELSE NULL END,
 inner_hash=CASE WHEN decision='admitted' THEN p_inner ELSE NULL END
 WHERE host=p_host;
 RETURN decision;
END
$finish$;


COMMIT;
