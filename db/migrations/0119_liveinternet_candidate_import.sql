BEGIN;
ALTER TABLE crawl.discovery_pool ADD COLUMN li_observed boolean NOT NULL DEFAULT false;
DO $check$
DECLARE n text;
BEGIN
 SELECT conname INTO STRICT n FROM pg_constraint WHERE conrelid='crawl.discovery_pool'::regclass AND contype='c' AND pg_get_constraintdef(oid) LIKE '%cardinality(ref_groups)%' AND pg_get_constraintdef(oid) LIKE '%cc_release%';
 EXECUTE format('ALTER TABLE crawl.discovery_pool DROP CONSTRAINT %I',n);
END
$check$;
ALTER TABLE crawl.discovery_pool ADD CHECK(cardinality(ref_groups) BETWEEN 0 AND 3 AND (cardinality(ref_groups)>0 OR cc_release IS NOT NULL OR li_observed));
-- Operator supplied rating snapshots are only candidate provenance, never approval.
CREATE FUNCTION crawl.import_li_candidates(p_hosts text[]) RETURNS TABLE(created integer,existing integer,skipped integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $li$
DECLARE st crawl.discovery_cursor%ROWTYPE; n integer; old integer; total integer;
BEGIN
 IF p_hosts IS NULL OR cardinality(p_hosts) NOT BETWEEN 1 AND 2000 OR array_ndims(p_hosts)<>1 OR EXISTS(SELECT 1 FROM unnest(p_hosts) h WHERE h IS NULL OR crawl.ru_discovery_host('https://'||h) IS DISTINCT FROM h) THEN RAISE EXCEPTION 'invalid rating candidate batch'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,102);
 SELECT * INTO STRICT st FROM crawl.discovery_cursor WHERE singleton FOR UPDATE;
 WITH input AS MATERIALIZED(SELECT DISTINCT h FROM unnest(p_hosts) x(h)), eligible AS MATERIALIZED(
 SELECT h FROM input WHERE NOT crawl.host_blocked('https://'||h)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||h,'http://'||h,'https://www.'||h,'http://www.'||h))
 ), known AS MATERIALIZED(SELECT e.h FROM eligible e JOIN crawl.discovery_pool p ON p.host=e.h),
 marked AS (UPDATE crawl.discovery_pool p SET li_observed=true FROM known k WHERE p.host=k.h AND NOT p.li_observed RETURNING p.host),
 fresh AS (INSERT INTO crawl.discovery_pool(host,preferred_origin,ref_groups,li_observed)
 SELECT e.h,'https://'||e.h,ARRAY[]::text[],true FROM eligible e WHERE NOT EXISTS(SELECT 1 FROM known k WHERE k.h=e.h)
 ORDER BY e.h LIMIT greatest(0,2000000-st.collected) ON CONFLICT(host) DO NOTHING RETURNING host)
 SELECT (SELECT count(*) FROM fresh),(SELECT count(*) FROM known),(SELECT count(*) FROM input) INTO n,old,total;
 UPDATE crawl.discovery_cursor SET collected=collected+n WHERE singleton;
 RETURN QUERY SELECT n,old,total-n-old;
END
$li$;
REVOKE ALL ON FUNCTION crawl.import_li_candidates(text[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION crawl.import_li_candidates(text[]) TO oly_source_admin;
CREATE INDEX discovery_probe_li_queue ON crawl.discovery_pool(next_probe_at,host) WHERE state IN ('pending','retry') AND li_observed;
CREATE OR REPLACE FUNCTION crawl.claim_ru_probe(p_token text) RETURNS TABLE(host text,origin text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $claim$
BEGIN
 IF p_token IS NULL OR p_token !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid probe token'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,103) THEN RETURN; END IF;
 UPDATE crawl.discovery_pool p SET state=CASE WHEN attempts>=3 THEN 'review' ELSE 'retry' END,reason='probe_expired',probe_token=NULL,probe_until=NULL,next_probe_at=clock_timestamp()+interval '1 day'
 WHERE p.host IN (SELECT v.host FROM crawl.discovery_pool v WHERE v.state='probing' AND v.probe_until<=clock_timestamp() ORDER BY v.probe_until LIMIT 20 FOR UPDATE SKIP LOCKED);
 IF (SELECT count(*) FROM crawl.discovery_pool p WHERE p.state='probing')>=8 THEN RETURN; END IF;
 -- Avoid spending three requests per candidate if admission cannot succeed.
 IF NOT EXISTS(SELECT 1 FROM crawl.capacity c WHERE c.singleton AND c.max_pending>(SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')) AND c.max_retained>(SELECT count(*) FROM crawl.jobs)) THEN RETURN; END IF;
 IF NOT EXISTS(SELECT 1 FROM crawl.http_budget b CROSS JOIN crawl.discovery_budget d WHERE b.singleton AND d.singleton
  AND b.budget_day<=(clock_timestamp() AT TIME ZONE 'UTC')::date AND d.budget_day<=(clock_timestamp() AT TIME ZONE 'UTC')::date
  AND (CASE WHEN b.budget_day=(clock_timestamp() AT TIME ZONE 'UTC')::date THEN b.reserved_count ELSE 0 END)+3<=b.daily_limit
  AND (CASE WHEN d.budget_day=(clock_timestamp() AT TIME ZONE 'UTC')::date THEN d.reserved ELSE 0 END)+3<=least(greatest(900,b.discovery_reserve),greatest(1,b.daily_limit/4))) THEN RETURN; END IF;
 RETURN QUERY WITH chosen AS (
 SELECT p.host FROM crawl.discovery_pool p
 WHERE p.state IN ('pending','retry') AND p.attempts<3 AND p.next_probe_at<=clock_timestamp() AND (cardinality(p.ref_groups)>=2 OR (p.cc_release='2026-sep-oct-nov' OR p.li_observed))
 AND ((p.cc_release='2026-sep-oct-nov' OR p.li_observed) OR p.last_seen>clock_timestamp()-interval '30 days') AND crawl.ru_discovery_host(p.preferred_origin)=p.host
 AND NOT crawl.host_blocked(p.preferred_origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host))
 AND ((p.cc_release='2026-sep-oct-nov' OR p.li_observed) OR (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h)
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
  IF NOT p.li_observed AND p.cc_release IS DISTINCT FROM '2026-sep-oct-nov' AND (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h) AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))<2 THEN decision:='review';detail:='referral_policy_changed';
  ELSIF EXISTS(SELECT 1 FROM corpus.revisions r WHERE r.content_hash IN (p_home,p_inner) LIMIT 1)
   OR EXISTS(SELECT 1 FROM crawl.discovery_pool q WHERE q.state='admitted' AND (q.home_hash IN (p_home,p_inner) OR q.inner_hash IN (p_home,p_inner))) THEN decision:='review';detail:='duplicate_content';
  ELSE
   SELECT * INTO STRICT cap FROM crawl.capacity WHERE singleton FOR UPDATE;
   IF (SELECT count(*) FROM crawl.origins)>=1200000 OR (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending THEN decision:='retry';detail:='capacity';
   ELSE
    SELECT * INTO STRICT imported FROM crawl.import_source_batch(ARRAY[p.preferred_origin],CASE WHEN p.li_observed THEN 'SmartDiscovery / LiveInternet operator snapshot: robots + two quality-checked pages; quota 20' WHEN p.cc_release='2026-sep-oct-nov' THEN 'SmartDiscovery / Common Crawl 2026-sep-oct-nov: robots + two distinct quality-checked Cyrillic pages; quota 20' ELSE 'SmartDiscovery: robots + two distinct quality-checked Cyrillic pages; quota 20' END,true,20);
    IF imported.created AND imported.seed_status='queued' THEN decision:='admitted';admitted_id:=imported.id;
    ELSE RAISE EXCEPTION 'probe admission not queued'; END IF;
   END IF;
  END IF;
 ELSIF p_reason IN ('adult_media','restricted_offer','unsafe_commercial','doorway_spam','parked_domain','soft_404','placeholder','robots_denied','noindex') THEN decision:='rejected';
 ELSIF p_reason IN ('budget','network','robots_unavailable','http_unavailable') AND (p.attempts<3 OR p_reason='budget') THEN decision:='retry';
 ELSE decision:='review'; END IF;
 UPDATE crawl.discovery_pool SET state=decision,reason=detail,checked_at=clock_timestamp(),probe_token=NULL,probe_until=NULL,
 preferred_origin=CASE WHEN decision='retry' AND detail IN ('network','http_unavailable','robots_unavailable') AND p.attempts=1 AND p.preferred_origin='https://'||p.host THEN 'https://www.'||p.host ELSE p.preferred_origin END,
 next_probe_at=clock_timestamp()+CASE WHEN detail='capacity' THEN greatest(600,p_delay) WHEN detail='budget' THEN greatest(3600,p_delay) ELSE greatest(86400,p_delay) END*interval '1 second',
 attempts=CASE WHEN detail IN ('budget','capacity') THEN greatest(0,attempts-1) ELSE attempts END,
 approved_origin_id=admitted_id,
 home_hash=CASE WHEN decision='admitted' THEN p_home ELSE NULL END,
 inner_hash=CASE WHEN decision='admitted' THEN p_inner ELSE NULL END
 WHERE host=p_host;
 RETURN decision;
END
$finish$;




COMMIT;
