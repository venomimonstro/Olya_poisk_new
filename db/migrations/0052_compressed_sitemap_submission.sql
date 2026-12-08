BEGIN;
-- Extend only the existing typed sitemap admission. Scope, limits, and ACL stay unchanged.
CREATE OR REPLACE FUNCTION workspace.submit_url(p_session bytea,p_project uuid,p_property uuid,p_url text,p_kind text)
RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text; page_path text; source_id bigint; site_limit integer;
 url_digest bytea; existing_url text; existing_depth integer; depth smallint;
 pending_limit integer; origin_pending_limit integer; retained_limit integer;
 saved_day date; today date; used_count integer; submitted timestamptz; inserted_id bigint;
BEGIN
 -- Capacity serialization requires fresh statement snapshots, as in frontier.Admit.
 IF current_setting('transaction_isolation')<>'read committed' THEN
  RAISE EXCEPTION 'submission requires read committed';
 END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/'
 OR p_kind IS NULL OR p_kind NOT IN ('page','sitemap') THEN
  RAISE EXCEPTION 'access denied' USING ERRCODE='42501';
 END IF;
 page_path:=substring(p_url FROM length(scope)+1);
 IF octet_length(page_path)>512 OR page_path COLLATE "C" !~ '^/[A-Za-z0-9._~/-]*$'
 OR length(page_path)-length(replace(page_path,'/',''))>6 OR position('//' IN page_path)>0
 OR lower(page_path COLLATE "C") ~ '/([.]|admin(/|$)|wp-admin(/|$)|wp-login[.]php(/|$)|login(/|$)|logout(/|$)|register(/|$)|cart(/|$)|checkout(/|$)|account(/|$)|search(/|$)|calendar(/|$)|api(/|$))'
 OR lower(page_path COLLATE "C")='/robots.txt' THEN
  RETURN 'not_eligible';
 END IF;
 depth:=0;
 IF p_kind='sitemap' THEN
  IF lower(page_path COLLATE "C") !~ '[.]xml([.]gz)? THEN RETURN 'not_eligible'; END IF;
  depth:=1;
 ELSIF lower(page_path COLLATE "C") ~ '[.](jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$' THEN
  RETURN 'not_eligible';
 END IF;
 url_digest:=sha256(convert_to(p_url,'UTF8'));
 -- Shared order: capacity -> origin; no existing job mutation.
 SELECT c.max_pending,c.max_per_origin,c.max_retained INTO pending_limit,origin_pending_limit,retained_limit
 FROM crawl.capacity c WHERE c.singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 SELECT o.id,o.discovery_limit INTO source_id,site_limit FROM crawl.origins o
 WHERE o.origin=scope AND o.allowed AND o.index_approved FOR SHARE;
 IF NOT FOUND THEN RETURN 'not_eligible'; END IF;
 IF EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=source_id AND d.url_hash=url_digest AND (NOT d.allowed OR d.url<>p_url))
 THEN RETURN 'not_eligible'; END IF;
 SELECT j.url,j.sitemap_depth INTO existing_url,existing_depth FROM crawl.jobs j
 WHERE j.origin_id=source_id AND j.url_hash=url_digest;
 IF FOUND THEN
  IF existing_url=p_url AND (existing_depth>0)=(depth>0) THEN RETURN 'already_known'; END IF;
  RETURN 'not_eligible';
 END IF;
 IF (SELECT count(*) FROM crawl.jobs)>=retained_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id)>=site_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=pending_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id AND state IN ('queued','leased'))>=origin_pending_limit
 OR (depth>0 AND (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id AND sitemap_depth>0)>=16)
 THEN RETURN 'capacity'; END IF;
 SELECT b.budget_day,b.used INTO saved_day,used_count FROM workspace.submission_budget b WHERE b.singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'submission budget unavailable'; END IF;
 submitted:=clock_timestamp(); today:=(submitted AT TIME ZONE 'UTC')::date;
 IF today<saved_day THEN RAISE EXCEPTION 'submission clock rollback'; END IF;
 IF today>saved_day THEN used_count:=0; END IF;
 IF used_count>=100 OR (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=source_id
 AND j.webmaster_submitted_at>submitted-interval '24 hours')>=5 THEN RETURN 'quota'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth,webmaster_submitted_at)
 VALUES(source_id,p_url,url_digest,80,submitted,depth,submitted)
 ON CONFLICT(origin_id,url_hash) DO NOTHING RETURNING id INTO inserted_id;
 IF inserted_id IS NULL THEN RETURN 'not_eligible'; END IF;
 UPDATE workspace.submission_budget SET budget_day=today,used=used_count+1 WHERE singleton;
 RETURN 'queued';
END $$;
 THEN RETURN 'not_eligible'; END IF;
  depth:=1;
 ELSIF lower(page_path COLLATE "C") ~ '[.](jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$' THEN
  RETURN 'not_eligible';
 END IF;
 url_digest:=sha256(convert_to(p_url,'UTF8'));
 -- Shared order: capacity -> origin; no existing job mutation.
 SELECT c.max_pending,c.max_per_origin,c.max_retained INTO pending_limit,origin_pending_limit,retained_limit
 FROM crawl.capacity c WHERE c.singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 SELECT o.id,o.discovery_limit INTO source_id,site_limit FROM crawl.origins o
 WHERE o.origin=scope AND o.allowed AND o.index_approved FOR SHARE;
 IF NOT FOUND THEN RETURN 'not_eligible'; END IF;
 IF EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=source_id AND d.url_hash=url_digest AND (NOT d.allowed OR d.url<>p_url))
 THEN RETURN 'not_eligible'; END IF;
 SELECT j.url,j.sitemap_depth INTO existing_url,existing_depth FROM crawl.jobs j
 WHERE j.origin_id=source_id AND j.url_hash=url_digest;
 IF FOUND THEN
  IF existing_url=p_url AND (existing_depth>0)=(depth>0) THEN RETURN 'already_known'; END IF;
  RETURN 'not_eligible';
 END IF;
 IF (SELECT count(*) FROM crawl.jobs)>=retained_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id)>=site_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=pending_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id AND state IN ('queued','leased'))>=origin_pending_limit
 OR (depth>0 AND (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id AND sitemap_depth>0)>=16)
 THEN RETURN 'capacity'; END IF;
 SELECT b.budget_day,b.used INTO saved_day,used_count FROM workspace.submission_budget b WHERE b.singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'submission budget unavailable'; END IF;
 submitted:=clock_timestamp(); today:=(submitted AT TIME ZONE 'UTC')::date;
 IF today<saved_day THEN RAISE EXCEPTION 'submission clock rollback'; END IF;
 IF today>saved_day THEN used_count:=0; END IF;
 IF used_count>=100 OR (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=source_id
 AND j.webmaster_submitted_at>submitted-interval '24 hours')>=5 THEN RETURN 'quota'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth,webmaster_submitted_at)
 VALUES(source_id,p_url,url_digest,80,submitted,depth,submitted)
 ON CONFLICT(origin_id,url_hash) DO NOTHING RETURNING id INTO inserted_id;
 IF inserted_id IS NULL THEN RETURN 'not_eligible'; END IF;
 UPDATE workspace.submission_budget SET budget_day=today,used=used_count+1 WHERE singleton;
 RETURN 'queued';
END $$;
REVOKE ALL ON FUNCTION workspace.submit_url(bytea,uuid,uuid,text,text) FROM PUBLIC;
COMMIT;
