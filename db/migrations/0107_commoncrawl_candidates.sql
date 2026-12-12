BEGIN;
-- Independent public graph provenance. Never fabricate local referrals.
ALTER TABLE crawl.discovery_pool ADD COLUMN cc_release text CHECK(cc_release='2026-sep-oct-nov');
ALTER TABLE crawl.discovery_pool DROP CONSTRAINT discovery_pool_ref_groups_check;
ALTER TABLE crawl.discovery_pool ADD CHECK(cardinality(ref_groups) BETWEEN 0 AND 3 AND (cardinality(ref_groups)>0 OR cc_release IS NOT NULL));
CREATE INDEX discovery_probe_cc_queue ON crawl.discovery_pool(next_probe_at,host) WHERE state IN ('pending','retry') AND (cardinality(ref_groups)>=2 OR cc_release IS NOT NULL);
-- Root operator only, shares collector cursor capacity and lock.
CREATE FUNCTION crawl.import_cc_ru_candidates(p_hosts text[]) RETURNS integer
LANGUAGE plpgsql SET search_path=pg_catalog AS $cc$
DECLARE st crawl.discovery_cursor%ROWTYPE; n integer;
BEGIN
 IF p_hosts IS NULL OR cardinality(p_hosts) NOT BETWEEN 1 AND 5000 OR array_ndims(p_hosts)<>1
 OR EXISTS(SELECT 1 FROM unnest(p_hosts) x(h) WHERE h IS NULL OR crawl.ru_discovery_host('https://'||h) IS DISTINCT FROM h)
 THEN RAISE EXCEPTION 'invalid external domain batch'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,102);
 SELECT * INTO STRICT st FROM crawl.discovery_cursor WHERE singleton FOR UPDATE;
 WITH candidate AS MATERIALIZED (
 SELECT DISTINCT h AS host FROM unnest(p_hosts) x(h)
 WHERE NOT crawl.host_blocked('https://'||h)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||h,'http://'||h,'https://www.'||h,'http://www.'||h))
 ), fresh AS (
 INSERT INTO crawl.discovery_pool(host,preferred_origin,ref_groups,cc_release)
 SELECT c.host,'https://'||c.host,ARRAY[]::text[],'2026-sep-oct-nov'
 FROM candidate c WHERE NOT EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.host=c.host)
 ORDER BY c.host LIMIT greatest(0,2000000-st.collected)
 ON CONFLICT(host) DO NOTHING RETURNING host
 ), linked AS (
 UPDATE crawl.discovery_pool p SET cc_release='2026-sep-oct-nov',last_seen=clock_timestamp()
 FROM candidate c WHERE p.host=c.host AND p.cc_release IS NULL AND p.state IN ('pending','retry')
 RETURNING p.host
 )
 SELECT count(*) INTO n FROM fresh;
 UPDATE crawl.discovery_cursor SET collected=collected+n WHERE singleton;
 RETURN n;
END
$cc$;
REVOKE ALL ON FUNCTION crawl.import_cc_ru_candidates(text[]) FROM PUBLIC;
CREATE OR REPLACE FUNCTION crawl.claim_ru_probe(p_token text) RETURNS TABLE(host text,origin text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $claim$
BEGIN
 IF p_token IS NULL OR p_token !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid probe token'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,103) THEN RETURN; END IF;
 UPDATE crawl.discovery_pool p SET state=CASE WHEN attempts>=3 THEN 'review' ELSE 'retry' END,reason='probe_expired',probe_token=NULL,probe_until=NULL,next_probe_at=clock_timestamp()+interval '1 day'
 WHERE p.host IN (SELECT v.host FROM crawl.discovery_pool v WHERE v.state='probing' AND v.probe_until<=clock_timestamp() ORDER BY v.probe_until LIMIT 20 FOR UPDATE SKIP LOCKED);
 IF EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.state='probing') THEN RETURN; END IF;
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
   IF (SELECT count(*) FROM crawl.origins)>=200000 OR (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending THEN decision:='retry';detail:='capacity';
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
