BEGIN;
ALTER TABLE crawl.discovery_pool
 ADD COLUMN state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','probing','retry','review','rejected','admitted')),
 ADD COLUMN reason text NOT NULL DEFAULT '',
 ADD COLUMN next_probe_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 ADD COLUMN probe_token text,
 ADD COLUMN probe_until timestamptz,
 ADD COLUMN probe_requests integer NOT NULL DEFAULT 0 CHECK(probe_requests BETWEEN 0 AND 3),
 ADD COLUMN attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3),
 ADD COLUMN approved_origin_id bigint REFERENCES crawl.origins(id),
 ADD COLUMN checked_at timestamptz,
 ADD COLUMN home_hash bytea,
 ADD COLUMN inner_hash bytea;
CREATE INDEX discovery_probe_queue ON crawl.discovery_pool(next_probe_at,host) WHERE state IN ('pending','retry') AND cardinality(ref_groups)>=2;
CREATE INDEX discovery_probe_expiry ON crawl.discovery_pool(probe_until) WHERE state='probing';
CREATE INDEX discovery_home_hash ON crawl.discovery_pool(home_hash) WHERE state='admitted';
CREATE INDEX discovery_inner_hash ON crawl.discovery_pool(inner_hash) WHERE state='admitted';
CREATE TABLE crawl.discovery_budget(singleton boolean PRIMARY KEY CHECK(singleton),budget_day date NOT NULL,reserved integer NOT NULL CHECK(reserved BETWEEN 0 AND 900));
INSERT INTO crawl.discovery_budget VALUES(true,(clock_timestamp() AT TIME ZONE 'UTC')::date,0);
REVOKE ALL ON crawl.discovery_budget FROM PUBLIC;
CREATE FUNCTION crawl.claim_ru_probe(p_token text) RETURNS TABLE(host text,origin text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $claim$
BEGIN
 IF p_token IS NULL OR p_token !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid probe token'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,103) THEN RETURN; END IF;
 UPDATE crawl.discovery_pool p SET state=CASE WHEN attempts>=3 THEN 'review' ELSE 'retry' END,reason='probe_expired',probe_token=NULL,probe_until=NULL,next_probe_at=clock_timestamp()+interval '1 day'
 WHERE p.host IN (SELECT v.host FROM crawl.discovery_pool v WHERE v.state='probing' AND v.probe_until<=clock_timestamp() ORDER BY v.probe_until LIMIT 20 FOR UPDATE SKIP LOCKED);
 IF EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.state='probing') THEN RETURN; END IF;
 IF EXISTS(SELECT 1 FROM crawl.discovery_budget b WHERE b.budget_day>=(clock_timestamp() AT TIME ZONE 'UTC')::date AND b.reserved>=898) THEN RETURN; END IF;
 RETURN QUERY WITH chosen AS (
 SELECT p.host FROM crawl.discovery_pool p
 WHERE p.state IN ('pending','retry') AND p.attempts<3 AND p.next_probe_at<=clock_timestamp() AND cardinality(p.ref_groups)>=2
 AND p.last_seen>clock_timestamp()-interval '30 days' AND crawl.ru_discovery_host(p.preferred_origin)=p.host
 AND NOT crawl.host_blocked(p.preferred_origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host))
 AND (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h)
 AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))>=2
 ORDER BY p.next_probe_at,p.host LIMIT 1 FOR UPDATE OF p SKIP LOCKED
 ) UPDATE crawl.discovery_pool p SET state='probing',attempts=p.attempts+1,probe_requests=0,probe_token=p_token,probe_until=clock_timestamp()+interval '90 seconds'
 FROM chosen c WHERE p.host=c.host RETURNING p.host,p.preferred_origin;
END
$claim$;
CREATE FUNCTION crawl.reserve_ru_probe(p_host text,p_token text,p_phase integer) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $reserve$
DECLARE p crawl.discovery_pool%ROWTYPE; b crawl.http_budget%ROWTYPE; sub crawl.discovery_budget%ROWTYPE; n timestamptz; today date; wait_ms integer;
BEGIN
 SELECT * INTO p FROM crawl.discovery_pool WHERE host=p_host FOR UPDATE;
 IF NOT FOUND OR p.state<>'probing' OR p.probe_token IS DISTINCT FROM p_token OR p.probe_until<=clock_timestamp()+interval '4 seconds' OR p_phase NOT BETWEEN 1 AND 3 OR p.probe_requests<>p_phase-1 OR crawl.ru_discovery_host(p.preferred_origin) IS DISTINCT FROM p.host
 OR crawl.host_blocked(p.preferred_origin) OR EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host)) THEN RETURN -1; END IF;
 SELECT * INTO STRICT b FROM crawl.http_budget WHERE singleton FOR UPDATE;
 SELECT * INTO STRICT sub FROM crawl.discovery_budget WHERE singleton FOR UPDATE;
 n:=clock_timestamp();today:=(n AT TIME ZONE 'UTC')::date;
 IF b.budget_day>today OR sub.budget_day>today THEN RETURN -1; END IF;
 IF b.budget_day<today THEN b.reserved_count:=0; END IF;
 IF sub.budget_day<today THEN sub.reserved:=0; END IF;
 IF b.reserved_count>=b.daily_limit OR sub.reserved>=least(900,greatest(1,b.daily_limit/10)) THEN RETURN -2; END IF;
 IF b.next_at>n THEN
  IF b.next_at>n+interval '5 seconds' THEN RETURN -2; END IF;
  wait_ms:=greatest(1,ceil(extract(epoch FROM b.next_at-n)*1000)::integer);RETURN wait_ms;
 END IF;
 UPDATE crawl.http_budget SET budget_day=today,reserved_count=b.reserved_count+1,next_at=n+interval '250 milliseconds' WHERE singleton;
 UPDATE crawl.discovery_budget SET budget_day=today,reserved=sub.reserved+1 WHERE singleton;
 UPDATE crawl.discovery_pool SET probe_requests=p_phase WHERE host=p_host;
 RETURN 0;
END
$reserve$;
CREATE FUNCTION crawl.finish_ru_probe(p_host text,p_token text,p_reason text,p_home bytea,p_inner bytea,p_delay integer) RETURNS text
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
  IF (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h) AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))<2 THEN decision:='review';detail:='referral_policy_changed';
  ELSIF EXISTS(SELECT 1 FROM corpus.revisions r WHERE r.content_hash IN (p_home,p_inner) LIMIT 1)
   OR EXISTS(SELECT 1 FROM crawl.discovery_pool q WHERE q.state='admitted' AND (q.home_hash IN (p_home,p_inner) OR q.inner_hash IN (p_home,p_inner))) THEN decision:='review';detail:='duplicate_content';
  ELSE
   SELECT * INTO STRICT cap FROM crawl.capacity WHERE singleton FOR UPDATE;
   IF (SELECT count(*) FROM crawl.origins)>=200000 OR (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending THEN decision:='retry';detail:='capacity';
   ELSE
    SELECT * INTO STRICT imported FROM crawl.import_source_batch(ARRAY[p.preferred_origin],'SmartDiscovery: robots + two distinct quality-checked Russian-language pages; provisional quota 20',true,20);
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
REVOKE ALL ON FUNCTION crawl.claim_ru_probe(text),crawl.reserve_ru_probe(text,text,integer),crawl.finish_ru_probe(text,text,text,bytea,bytea,integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION crawl.claim_ru_probe(text),crawl.reserve_ru_probe(text,text,integer),crawl.finish_ru_probe(text,text,text,bytea,bytea,integer) TO oly_crawl;
COMMIT;
