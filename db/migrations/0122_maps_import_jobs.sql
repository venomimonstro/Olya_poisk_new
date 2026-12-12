BEGIN;
ALTER TABLE crawl.discovery_pool ADD COLUMN maps_observed boolean NOT NULL DEFAULT false;
DO $check$
DECLARE n text;
BEGIN
 SELECT conname INTO STRICT n FROM pg_constraint WHERE conrelid='crawl.discovery_pool'::regclass AND contype='c' AND pg_get_constraintdef(oid) LIKE '%cardinality(ref_groups)%' AND pg_get_constraintdef(oid) LIKE '%li_observed%';
 EXECUTE format('ALTER TABLE crawl.discovery_pool DROP CONSTRAINT %I',n);
END
$check$;
ALTER TABLE crawl.discovery_pool ADD CHECK(cardinality(ref_groups) BETWEEN 0 AND 3 AND (cardinality(ref_groups)>0 OR cc_release IS NOT NULL OR li_observed OR maps_observed));
CREATE FUNCTION business.map_host_active(p_host text) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $host$
 SELECT EXISTS(SELECT 1 FROM business.organizations o JOIN business.branches b ON b.organization_id=o.id AND b.source_id=o.source_id JOIN business.sources s ON s.id=o.source_id
 WHERE o.active AND b.active AND s.approved AND s.approved_until>statement_timestamp() AND o.host<>'' AND regexp_replace(o.host,'^www[.]','')=p_host
 AND b.latitude IS NOT NULL AND b.observed_at>statement_timestamp()-interval '365 days')
$host$;
REVOKE ALL ON FUNCTION business.map_host_active(text) FROM PUBLIC;
-- Existing probe functions retain their owner and grants. Grant the helper
-- only to the owner if it differs from the migration role.
DO $grant$
DECLARE n text;
BEGIN SELECT pg_get_userbyid(proowner) INTO STRICT n FROM pg_proc WHERE oid='crawl.claim_ru_probe(text)'::regprocedure;
 EXECUTE format('GRANT USAGE ON SCHEMA business TO %I',n);
 EXECUTE format('GRANT EXECUTE ON FUNCTION business.map_host_active(text) TO %I',n);
 SELECT pg_get_userbyid(proowner) INTO STRICT n FROM pg_proc WHERE oid='crawl.finish_ru_probe(text,text,text,bytea,bytea,integer)'::regprocedure;
 EXECUTE format('GRANT USAGE ON SCHEMA business TO %I',n);
 EXECUTE format('GRANT EXECUTE ON FUNCTION business.map_host_active(text) TO %I',n);
END
$grant$;
CREATE FUNCTION business.map_discover_hosts(p_hosts text[]) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $discover$
DECLARE st crawl.discovery_cursor%ROWTYPE; n integer;
BEGIN
 IF p_hosts IS NULL OR cardinality(p_hosts) NOT BETWEEN 1 AND 100 THEN RAISE EXCEPTION 'invalid host batch';END IF;
 PERFORM pg_advisory_xact_lock(187823106,102);
 SELECT * INTO STRICT st FROM crawl.discovery_cursor WHERE singleton FOR UPDATE;
 WITH candidates AS MATERIALIZED (
 SELECT DISTINCT crawl.ru_discovery_host('https://'||h) AS host FROM unnest(p_hosts) x(h)
 WHERE h IS NOT NULL AND business.map_host_active(regexp_replace(h,'^www[.]',''))
 ), eligible AS MATERIALIZED (
 SELECT host FROM candidates c WHERE host IS NOT NULL AND NOT crawl.host_blocked('https://'||host)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||c.host,'http://'||c.host,'https://www.'||c.host,'http://www.'||c.host))
 ), marked AS (
 UPDATE crawl.discovery_pool p SET maps_observed=true FROM eligible e WHERE p.host=e.host AND NOT p.maps_observed RETURNING p.host
 ), fresh AS (
 INSERT INTO crawl.discovery_pool(host,preferred_origin,ref_groups,maps_observed)
 SELECT e.host,'https://'||e.host,ARRAY[]::text[],true FROM eligible e WHERE NOT EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.host=e.host)
 ORDER BY e.host LIMIT greatest(0,2000000-st.collected) ON CONFLICT(host) DO NOTHING RETURNING host
 )
 SELECT count(*) INTO n FROM fresh;
 UPDATE crawl.discovery_cursor SET collected=collected+n WHERE singleton;
 RETURN n;
END
$discover$;
REVOKE ALL ON FUNCTION business.map_discover_hosts(text[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION business.map_discover_hosts(text[]) TO oly_source_admin;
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
 WHERE p.state IN ('pending','retry') AND p.attempts<3 AND p.next_probe_at<=clock_timestamp() AND (cardinality(p.ref_groups)>=2 OR (p.cc_release='2026-sep-oct-nov' OR p.li_observed OR (p.maps_observed AND business.map_host_active(p.host))))
 AND ((p.cc_release='2026-sep-oct-nov' OR p.li_observed OR (p.maps_observed AND business.map_host_active(p.host))) OR p.last_seen>clock_timestamp()-interval '30 days') AND crawl.ru_discovery_host(p.preferred_origin)=p.host
 AND NOT crawl.host_blocked(p.preferred_origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host))
 AND ((p.cc_release='2026-sep-oct-nov' OR p.li_observed OR (p.maps_observed AND business.map_host_active(p.host))) OR (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h)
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
  IF NOT p.li_observed AND NOT (p.maps_observed AND business.map_host_active(p.host)) AND p.cc_release IS DISTINCT FROM '2026-sep-oct-nov' AND (SELECT count(*) FROM unnest(p.ref_groups) g(h) WHERE NOT crawl.host_blocked('https://'||g.h) AND EXISTS(SELECT 1 FROM crawl.origins o WHERE o.allowed AND o.index_approved AND o.origin IN ('https://'||g.h,'http://'||g.h,'https://www.'||g.h,'http://www.'||g.h)))<2 THEN decision:='review';detail:='referral_policy_changed';
  ELSIF EXISTS(SELECT 1 FROM corpus.revisions r WHERE r.content_hash IN (p_home,p_inner) LIMIT 1)
   OR EXISTS(SELECT 1 FROM crawl.discovery_pool q WHERE q.state='admitted' AND (q.home_hash IN (p_home,p_inner) OR q.inner_hash IN (p_home,p_inner))) THEN decision:='review';detail:='duplicate_content';
  ELSE
   SELECT * INTO STRICT cap FROM crawl.capacity WHERE singleton FOR UPDATE;
   IF (SELECT count(*) FROM crawl.origins)>=1200000 OR (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending THEN decision:='retry';detail:='capacity';
   ELSE
    SELECT * INTO STRICT imported FROM crawl.import_source_batch(ARRAY[p.preferred_origin],CASE WHEN p.maps_observed AND business.map_host_active(p.host) THEN 'SmartDiscovery / AIONET Maps: verified directory evidence plus normal crawl quality gate' WHEN p.li_observed THEN 'SmartDiscovery / LiveInternet operator snapshot: robots + two quality-checked pages; quota 20' WHEN p.cc_release='2026-sep-oct-nov' THEN 'SmartDiscovery / Common Crawl 2026-sep-oct-nov: robots + two distinct quality-checked Cyrillic pages; quota 20' ELSE 'SmartDiscovery: robots + two distinct quality-checked Cyrillic pages; quota 20' END,true,20);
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





CREATE INDEX discovery_probe_maps_queue ON crawl.discovery_pool(next_probe_at,host) WHERE state IN ('pending','retry') AND maps_observed;

CREATE TABLE business.map_jobs(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,source_id bigint NOT NULL REFERENCES business.sources(id),
 city text NOT NULL CHECK(city~'^[a-z0-9_-]{1,64}$'), category text NOT NULL CHECK(category~'^[a-z0-9_-]{0,64}$'),
 format text NOT NULL CHECK(format IN ('osm','2gis','jsonl')), state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','paused','done','error')),
 byte_offset bigint NOT NULL DEFAULT 0 CHECK(byte_offset>=0), file_size bigint NOT NULL DEFAULT 0, file_mtime bigint NOT NULL DEFAULT 0, file_fingerprint text NOT NULL DEFAULT '',
 scanned bigint NOT NULL DEFAULT 0, imported bigint NOT NULL DEFAULT 0, discovered bigint NOT NULL DEFAULT 0, message text NOT NULL DEFAULT '', updated_at timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON business.map_jobs FROM PUBLIC;
CREATE FUNCTION business.map_start_job(p_source bigint,p_city text,p_category text,p_format text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $job$
DECLARE v bigint;
BEGIN
 IF business.map_city_name(p_city) IS NULL OR p_category !~ '^[a-z0-9_-]{0,64}$' OR p_format NOT IN ('osm','2gis','jsonl') THEN RAISE EXCEPTION 'invalid job';END IF;
 PERFORM pg_advisory_xact_lock(187823106,121);
 IF NOT EXISTS(SELECT 1 FROM business.sources s WHERE s.id=p_source AND s.approved AND s.approved_until>clock_timestamp()) THEN RAISE EXCEPTION 'source unavailable';END IF;
 IF (SELECT count(*) FROM business.map_jobs WHERE state='queued')>=30 THEN RAISE EXCEPTION 'job queue full';END IF;
 INSERT INTO business.map_jobs(source_id,city,category,format) VALUES(p_source,p_city,p_category,p_format) RETURNING id INTO v;RETURN v;
END
$job$;
CREATE FUNCTION business.map_control_job(p_id bigint,p_action text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $control$
BEGIN
 IF p_action='pause' THEN UPDATE business.map_jobs SET state='paused',updated_at=clock_timestamp() WHERE id=p_id AND state='queued';
 ELSIF p_action='resume' THEN UPDATE business.map_jobs SET state='queued',message='',updated_at=clock_timestamp() WHERE id=p_id AND state IN ('paused','error');
 ELSE RAISE EXCEPTION 'invalid action';END IF;
END
$control$;
CREATE FUNCTION business.map_list_jobs() RETURNS SETOF business.map_jobs
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $list$ SELECT * FROM business.map_jobs ORDER BY id DESC LIMIT 100 $list$;
CREATE FUNCTION business.map_next_job() RETURNS SETOF business.map_jobs
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $next$ SELECT * FROM business.map_jobs WHERE state='queued' ORDER BY updated_at,id LIMIT 1 $next$;
CREATE FUNCTION business.map_job_checkpoint(p_id bigint,p_old bigint,p_new bigint,p_size bigint,p_mtime bigint,p_fingerprint text,p_scanned integer,p_imported integer,p_discovered integer,p_state text,p_message text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $checkpoint$
BEGIN
 IF p_new<p_old OR p_new>p_size OR p_scanned NOT BETWEEN 0 AND 500 OR p_imported NOT BETWEEN 0 AND p_scanned OR p_discovered NOT BETWEEN 0 AND p_imported OR p_state NOT IN ('queued','done','error') OR length(p_message)>300 OR length(p_fingerprint)>128 THEN RAISE EXCEPTION 'invalid checkpoint';END IF;
 UPDATE business.map_jobs SET byte_offset=p_new,file_size=p_size,file_mtime=p_mtime,file_fingerprint=p_fingerprint,scanned=scanned+p_scanned,imported=imported+p_imported,discovered=discovered+p_discovered,
 state=CASE WHEN state='paused' THEN 'paused' ELSE p_state END,message=p_message,updated_at=clock_timestamp() WHERE id=p_id AND byte_offset=p_old AND state IN ('queued','paused');
 RETURN FOUND;
END
$checkpoint$;
REVOKE ALL ON FUNCTION business.map_start_job(bigint,text,text,text),business.map_control_job(bigint,text),business.map_list_jobs(),business.map_next_job(),business.map_job_checkpoint(bigint,bigint,bigint,bigint,bigint,text,integer,integer,integer,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION business.map_start_job(bigint,text,text,text),business.map_control_job(bigint,text),business.map_list_jobs(),business.map_next_job(),business.map_job_checkpoint(bigint,bigint,bigint,bigint,bigint,text,integer,integer,integer,text,text) TO oly_source_admin;
COMMIT;
