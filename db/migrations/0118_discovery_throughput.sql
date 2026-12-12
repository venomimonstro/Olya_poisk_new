BEGIN;
-- Raise only the reviewed operator envelope; the existing counters remain intact.
DO $bounds$
DECLARE n text;
BEGIN
 SELECT conname INTO STRICT n FROM pg_constraint
 WHERE conrelid='crawl.http_budget'::regclass AND contype='c'
 AND pg_get_constraintdef(oid) LIKE '%discovery_reserve%' AND pg_get_constraintdef(oid) LIKE '%40000%';
 EXECUTE format('ALTER TABLE crawl.http_budget DROP CONSTRAINT %I',n);
END
$bounds$;
ALTER TABLE crawl.http_budget ADD CONSTRAINT http_budget_discovery_r36 CHECK(discovery_reserve BETWEEN 0 AND least(100000,daily_limit/4));
ALTER TABLE crawl.discovery_budget DROP CONSTRAINT discovery_budget_reserved_check;
ALTER TABLE crawl.discovery_budget ADD CONSTRAINT discovery_budget_reserved_check CHECK(reserved BETWEEN 0 AND 100000);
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


CREATE OR REPLACE FUNCTION crawl.reserve_ru_probe(p_host text,p_token text,p_phase integer) RETURNS integer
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
 IF b.reserved_count>=b.daily_limit OR sub.reserved>=least(greatest(900,b.discovery_reserve),greatest(1,b.daily_limit/4)) THEN RETURN -2; END IF;
 IF b.next_at>n THEN
  IF b.next_at>n+interval '5 seconds' THEN RETURN -2; END IF;
  wait_ms:=greatest(1,ceil(extract(epoch FROM b.next_at-n)*1000)::integer);RETURN wait_ms;
 END IF;
 UPDATE crawl.http_budget SET budget_day=today,reserved_count=b.reserved_count+1,next_at=n+b.request_interval_ms*interval '1 millisecond' WHERE singleton;
 UPDATE crawl.discovery_budget SET budget_day=today,reserved=sub.reserved+1 WHERE singleton;
 UPDATE crawl.discovery_pool SET probe_requests=p_phase WHERE host=p_host;
 RETURN 0;
END
$reserve$;


COMMIT;
