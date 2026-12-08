BEGIN;
-- Operator-only source management, bounded reads and audited typed admissions.
GRANT SELECT ON crawl.jobs,crawl.capacity TO oly_source_gate;
GRANT UPDATE(singleton) ON crawl.capacity TO oly_source_gate;
GRANT INSERT(origin_id,url,url_hash,priority,due_at,sitemap_depth) ON crawl.jobs TO oly_source_gate;
GRANT USAGE ON SEQUENCE crawl.jobs_id_seq TO oly_source_gate;
GRANT SELECT(id,origin_id,url_hash,url,allowed) ON corpus.documents TO oly_source_gate;
GRANT SELECT ON crawl.source_audit TO oly_source_gate;
CREATE FUNCTION crawl.import_sources(p_origins text[],p_reason text)
RETURNS TABLE(origin text,id bigint,created boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE item text; actual bigint;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_origins IS NULL OR cardinality(p_origins) NOT BETWEEN 1 AND 100 OR array_ndims(p_origins)<>1 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid import'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 FOREACH item IN ARRAY p_origins LOOP
  IF item IS NULL OR octet_length(item)>512 OR item !~ '^https?://[a-z0-9.-]+$' THEN RAISE EXCEPTION 'invalid origin'; END IF;
  SELECT o.id INTO actual FROM crawl.origins o WHERE o.origin=item;
  IF FOUND THEN RETURN QUERY SELECT item,actual,false;
  ELSE actual:=crawl.register_source(item,p_reason);RETURN QUERY SELECT item,actual,true;
  END IF;
 END LOOP;
END $$;
REVOKE ALL ON FUNCTION crawl.import_sources(text[],text) FROM PUBLIC;
ALTER FUNCTION crawl.import_sources(text[],text) OWNER TO oly_source_gate;

CREATE FUNCTION crawl.source_queue(p_id bigint)
RETURNS TABLE(state text,kind text,items bigint,earliest timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_id IS NULL OR p_id<1 OR NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.id=p_id) THEN RAISE EXCEPTION 'unknown source'; END IF;
 RETURN QUERY SELECT j.state,CASE WHEN j.sitemap_depth>0 THEN 'sitemap' ELSE 'page' END,count(*),min(j.due_at)
 FROM crawl.jobs j WHERE j.origin_id=p_id GROUP BY j.state,(j.sitemap_depth>0) ORDER BY j.state,(j.sitemap_depth>0);
END $$;
REVOKE ALL ON FUNCTION crawl.source_queue(bigint) FROM PUBLIC;
ALTER FUNCTION crawl.source_queue(bigint) OWNER TO oly_source_gate;

CREATE TABLE crawl.seed_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 job_id bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('page','sitemap')),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 1024),
 actor text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX seed_audit_origin ON crawl.seed_audit(origin_id,id DESC);
REVOKE ALL ON crawl.seed_audit FROM PUBLIC;
GRANT INSERT(origin_id,job_id,kind,reason,actor),SELECT ON crawl.seed_audit TO oly_source_gate;
GRANT USAGE ON SEQUENCE crawl.seed_audit_id_seq TO oly_source_gate;
CREATE FUNCTION crawl.seed_source(p_id bigint,p_expected bigint,p_url text,p_kind text,p_reason text)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o crawl.origins%ROWTYPE; cap crawl.capacity%ROWTYPE; path text; d bytea; depth smallint; actual bigint; existing text; old_depth smallint;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_id IS NULL OR p_id<1 OR p_expected IS NULL OR p_expected<1
 OR p_url IS NULL OR octet_length(p_url)>1024 OR p_kind IS NULL OR p_kind NOT IN ('page','sitemap')
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid seed'; END IF;
 SELECT * INTO cap FROM crawl.capacity WHERE singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 SELECT * INTO o FROM crawl.origins WHERE id=p_id FOR SHARE;
 IF NOT FOUND OR o.policy_version<>p_expected OR NOT o.allowed OR NOT o.index_approved THEN RAISE EXCEPTION 'source not approved or version conflict'; END IF;
 IF left(p_url,length(o.origin)+1) IS DISTINCT FROM o.origin||'/' THEN RETURN 'not_eligible'; END IF;
 path:=substring(p_url FROM length(o.origin)+1);
 IF octet_length(path)>512 OR path COLLATE "C" !~ '^/[A-Za-z0-9._~/-]*$' OR position('//' IN path)>0 OR length(path)-length(replace(path,'/',''))>6
 OR lower(path COLLATE "C") ~ '/([.]|admin(/|$)|wp-admin(/|$)|wp-login[.]php(/|$)|login(/|$)|logout(/|$)|register(/|$)|cart(/|$)|checkout(/|$)|account(/|$)|search(/|$)|calendar(/|$)|api(/|$))'
 OR lower(path COLLATE "C")='/robots.txt' THEN RETURN 'not_eligible'; END IF;
 depth:=0;
 IF p_kind='sitemap' THEN
  IF lower(path COLLATE "C") !~ '[.]xml([.]gz)?$' THEN RETURN 'not_eligible'; END IF;
  depth:=1;
 ELSIF lower(path COLLATE "C") ~ '[.](jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$' THEN RETURN 'not_eligible'; END IF;
 d:=sha256(convert_to(p_url,'UTF8'));
 IF EXISTS(SELECT 1 FROM corpus.documents c WHERE c.origin_id=p_id AND c.url_hash=d AND (NOT c.allowed OR c.url<>p_url)) THEN RETURN 'not_eligible'; END IF;
 SELECT j.url,j.sitemap_depth INTO existing,old_depth FROM crawl.jobs j WHERE j.origin_id=p_id AND j.url_hash=d;
 IF FOUND THEN
  IF existing=p_url AND (old_depth>0)=(depth>0) THEN RETURN 'already_known'; END IF;
  RETURN 'not_eligible';
 END IF;
 IF (SELECT count(*) FROM crawl.jobs)>=cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=p_id)>=o.discovery_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))>=cap.max_pending
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=p_id AND state IN ('queued','leased'))>=cap.max_per_origin
 OR (depth>0 AND (SELECT count(*) FROM crawl.jobs WHERE origin_id=p_id AND sitemap_depth>0)>=16) THEN RETURN 'capacity'; END IF;
 INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth)
 VALUES(p_id,p_url,d,80,clock_timestamp(),depth) ON CONFLICT(origin_id,url_hash) DO NOTHING RETURNING id INTO actual;
 IF actual IS NULL THEN RETURN 'not_eligible'; END IF;
 INSERT INTO crawl.seed_audit(origin_id,job_id,kind,reason,actor) VALUES(p_id,actual,p_kind,btrim(p_reason),session_user);
 RETURN 'queued';
END $$;
REVOKE ALL ON FUNCTION crawl.seed_source(bigint,bigint,text,text,text) FROM PUBLIC;
ALTER FUNCTION crawl.seed_source(bigint,bigint,text,text,text) OWNER TO oly_source_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION crawl.import_sources(text[],text),crawl.source_queue(bigint),crawl.seed_source(bigint,bigint,text,text,text) TO oly_source_admin';
  EXECUTE 'GRANT SELECT ON crawl.seed_audit TO oly_source_admin';
 END IF;
END $$;
COMMIT;
