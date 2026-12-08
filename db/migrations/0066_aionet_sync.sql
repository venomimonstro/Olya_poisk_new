BEGIN;
ALTER TABLE crawl.jobs ADD COLUMN sync_requested_at timestamptz;
CREATE TABLE workspace.sync_keys(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 property_id uuid NOT NULL,
 project_id uuid NOT NULL,
 scope text NOT NULL,
 protocol text NOT NULL CHECK(protocol IN ('native','indexnow')),
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 issued_by uuid NOT NULL REFERENCES identity.accounts(id),
 verified_at timestamptz NOT NULL,
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 FOREIGN KEY(property_id,project_id) REFERENCES workspace.properties(id,project_id),
 UNIQUE(property_id,protocol),UNIQUE(scope,protocol,digest)
);
CREATE TABLE workspace.sync_receipts(
 key_id uuid NOT NULL REFERENCES workspace.sync_keys(id) ON DELETE CASCADE,
 event_id uuid NOT NULL,
 payload_hash bytea NOT NULL CHECK(octet_length(payload_hash)=32),
 result jsonb NOT NULL,
 received_at timestamptz NOT NULL,
 PRIMARY KEY(key_id,event_id)
);
CREATE INDEX sync_keys_expiry ON workspace.sync_keys(expires_at,id);
CREATE INDEX sync_receipts_age ON workspace.sync_receipts(received_at);
CREATE TABLE workspace.sync_budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 day date NOT NULL DEFAULT ((clock_timestamp() AT TIME ZONE 'UTC')::date),
 used integer NOT NULL DEFAULT 0 CHECK(used BETWEEN 0 AND 1000)
);
INSERT INTO workspace.sync_budget DEFAULT VALUES;
CREATE TABLE workspace.sync_origin_budget(
 origin_id bigint PRIMARY KEY REFERENCES crawl.origins(id) ON DELETE CASCADE,
 day date NOT NULL,
 used integer NOT NULL CHECK(used BETWEEN 0 AND 50)
);
REVOKE ALL ON workspace.sync_keys,workspace.sync_receipts,workspace.sync_budget,workspace.sync_origin_budget FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE,DELETE ON workspace.sync_keys,workspace.sync_receipts,workspace.sync_origin_budget TO oly_workspace_gate;
GRANT SELECT,UPDATE ON workspace.sync_budget TO oly_workspace_gate;
GRANT SELECT(sync_requested_at),INSERT(sync_requested_at),UPDATE(sync_requested_at) ON crawl.jobs TO oly_workspace_gate;

CREATE FUNCTION workspace.sync_manage(p_session bytea,p_project uuid,p_property uuid,p_protocol text,p_digest bytea,p_action text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; scope text; verified timestamptz; deadline timestamptz; stamp timestamptz;
BEGIN
 IF p_protocol IS NULL OR p_protocol NOT IN ('native','indexnow') OR p_action IS NULL OR p_action NOT IN ('issue','revoke') OR p_action='issue' AND octet_length(p_digest) IS DISTINCT FROM 32 THEN RAISE EXCEPTION 'invalid key action'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 actor:=workspace.session_actor(p_session);
 SELECT p.origin,p.verified_at,p.verification_expires_at INTO scope,verified,deadline FROM workspace.properties p WHERE p.id=p_property AND p.project_id=p_project;
 stamp:=clock_timestamp();
 IF p_action='revoke' THEN DELETE FROM workspace.sync_keys WHERE property_id=p_property AND protocol=p_protocol; RETURN; END IF;
 IF EXISTS(SELECT 1 FROM workspace.sync_keys WHERE property_id=p_property AND protocol=p_protocol AND issued_at>stamp-interval '60 seconds') THEN RAISE EXCEPTION 'key cooldown'; END IF;
 DELETE FROM workspace.sync_keys WHERE property_id=p_property AND protocol=p_protocol;
 INSERT INTO workspace.sync_keys(property_id,project_id,scope,protocol,digest,issued_by,verified_at,issued_at,expires_at)
 VALUES(p_property,p_project,scope,p_protocol,p_digest,actor,verified,stamp,least(deadline,stamp+interval '30 days'));
END $$;
REVOKE ALL ON FUNCTION workspace.sync_manage(bytea,uuid,uuid,text,bytea,text) FROM PUBLIC;
ALTER FUNCTION workspace.sync_manage(bytea,uuid,uuid,text,bytea,text) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.sync_status(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(protocol text,expires_at timestamptz,active boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT k.protocol,k.expires_at,k.expires_at>clock_timestamp() AND k.verified_at=p.verified_at AND EXISTS(SELECT 1 FROM workspace.memberships m JOIN identity.accounts a ON a.id=m.account_id WHERE m.project_id=k.project_id AND m.account_id=k.issued_by AND m.role='owner' AND m.revoked_at IS NULL AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL)
 FROM workspace.sync_keys k JOIN workspace.properties p ON p.id=k.property_id WHERE k.property_id=p_property AND k.project_id=p_project ORDER BY k.protocol;
END $$;
REVOKE ALL ON FUNCTION workspace.sync_status(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.sync_status(bytea,uuid,uuid) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.sync_receive(p_scope text,p_protocol text,p_digest bytea,p_event uuid,p_action text,p_urls text[]) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE k workspace.sync_keys%ROWTYPE; locked_key uuid; source_id bigint; site_limit integer; cap crawl.capacity%ROWTYPE;
 stamp timestamptz; today date; saved_day date; global_used integer; origin_day date; origin_used integer;
 item text; page_path text; h bytea; job record; payload bytea; prior workspace.sync_receipts%ROWTYPE;
 n integer; new_count integer:=0; queued integer:=0; scheduled integer:=0; ignored integer:=0; reply jsonb;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_scope IS NULL OR octet_length(p_scope)>512 OR p_scope !~ '^https://[a-z0-9.-]+$'
 OR p_protocol IS NULL OR p_protocol NOT IN ('native','indexnow') OR octet_length(p_digest) IS DISTINCT FROM 32 OR p_event IS NULL
 OR p_action IS NULL OR p_action NOT IN ('update','delete') OR p_protocol='indexnow' AND p_action<>'update'
 OR p_urls IS NULL OR array_ndims(p_urls) IS DISTINCT FROM 1 OR cardinality(p_urls) NOT BETWEEN 1 AND 20 THEN RETURN jsonb_build_object('status','invalid'); END IF;
 n:=cardinality(p_urls);
 IF (SELECT count(DISTINCT x) FROM unnest(p_urls) x)<>n THEN RETURN jsonb_build_object('status','invalid'); END IF;
 FOREACH item IN ARRAY p_urls LOOP
  IF item IS NULL OR octet_length(item)>1024 OR left(item,length(p_scope)+1) IS DISTINCT FROM p_scope||'/' THEN RETURN jsonb_build_object('status','invalid'); END IF;
  page_path:=substring(item FROM length(p_scope)+1);
  IF octet_length(page_path)>512 OR page_path COLLATE "C" !~ '^/[A-Za-z0-9._~/-]*$' OR position('//' IN page_path)>0 OR length(page_path)-length(replace(page_path,'/',''))>6
  OR lower(page_path COLLATE "C") ~ '/([.]|admin(/|$)|wp-admin(/|$)|wp-login[.]php(/|$)|login(/|$)|logout(/|$)|register(/|$)|cart(/|$)|checkout(/|$)|account(/|$)|search(/|$)|calendar(/|$)|api(/|$))'
  OR lower(page_path COLLATE "C")='/robots.txt'
  OR lower(page_path COLLATE "C") ~ '[.](jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$' THEN RETURN jsonb_build_object('status','invalid'); END IF;
 END LOOP;
 SELECT * INTO k FROM workspace.sync_keys WHERE scope=p_scope AND protocol=p_protocol AND digest=p_digest;
 IF NOT FOUND THEN RETURN jsonb_build_object('status','denied'); END IF;
 -- Serialize with owner transfer, property reset and key rotation.
 locked_key:=k.id;
 PERFORM 1 FROM workspace.projects WHERE id=k.project_id FOR UPDATE;
 IF NOT FOUND THEN RETURN jsonb_build_object('status','denied'); END IF;
 SELECT s.* INTO k FROM workspace.sync_keys s JOIN workspace.properties p ON p.id=s.property_id AND p.project_id=s.project_id
 JOIN workspace.memberships m ON m.project_id=s.project_id AND m.account_id=s.issued_by AND m.role='owner' AND m.revoked_at IS NULL
 JOIN identity.accounts a ON a.id=m.account_id AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL
 WHERE s.id=locked_key AND s.scope=p_scope AND s.protocol=p_protocol AND s.digest=p_digest AND s.expires_at>clock_timestamp()
 AND p.origin=s.scope AND p.revoked_at IS NULL AND p.verified_at=s.verified_at AND p.verification_expires_at>clock_timestamp() FOR UPDATE OF s;
 IF NOT FOUND THEN RETURN jsonb_build_object('status','denied'); END IF;
 payload:=sha256(convert_to(jsonb_build_array(p_action,p_urls)::text,'UTF8'));
 IF p_protocol='native' THEN
  SELECT * INTO prior FROM workspace.sync_receipts WHERE key_id=k.id AND event_id=p_event;
  IF FOUND THEN
   IF prior.payload_hash<>payload THEN RETURN jsonb_build_object('status','conflict'); END IF;
   RETURN prior.result||jsonb_build_object('replayed',true);
  END IF;
 END IF;
 SELECT * INTO cap FROM crawl.capacity WHERE singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 SELECT o.id,o.discovery_limit INTO source_id,site_limit FROM crawl.origins o WHERE o.origin=p_scope AND o.allowed AND o.index_approved FOR UPDATE;
 IF NOT FOUND THEN RETURN jsonb_build_object('status','denied'); END IF;
 SELECT day,used INTO saved_day,global_used FROM workspace.sync_budget WHERE singleton FOR UPDATE;
 stamp:=clock_timestamp();today:=(stamp AT TIME ZONE 'UTC')::date;
 IF k.expires_at<=stamp OR saved_day>today OR NOT EXISTS(SELECT 1 FROM workspace.properties q JOIN identity.accounts a ON a.id=k.issued_by WHERE q.id=k.property_id AND q.project_id=k.project_id AND q.revoked_at IS NULL AND q.verified_at=k.verified_at AND q.verification_expires_at>stamp AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL) THEN RETURN jsonb_build_object('status','denied'); END IF;
 IF saved_day<today THEN global_used:=0; END IF;
 SELECT day,used INTO origin_day,origin_used FROM workspace.sync_origin_budget WHERE origin_id=source_id;
 IF origin_day>today THEN RAISE EXCEPTION 'clock rollback'; END IF;
 IF origin_day IS NULL OR origin_day<today THEN origin_used:=0; END IF;
 IF global_used+n>1000 OR origin_used+n>50 THEN RETURN jsonb_build_object('status','quota'); END IF;
 UPDATE workspace.sync_budget SET day=today,used=global_used+n WHERE singleton;
 INSERT INTO workspace.sync_origin_budget(origin_id,day,used) VALUES(source_id,today,origin_used+n) ON CONFLICT(origin_id) DO UPDATE SET day=excluded.day,used=excluded.used;
 -- Count new eligible URLs before any admission. No partial capacity writes.
 IF p_action='update' THEN
  SELECT count(*) INTO new_count FROM unnest(p_urls) x(url)
  WHERE NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=source_id AND j.url_hash=sha256(convert_to(x.url,'UTF8')))
  AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=source_id AND d.url_hash=sha256(convert_to(x.url,'UTF8')) AND (NOT d.allowed OR d.url<>x.url));
 END IF;
 IF new_count>0 AND ((SELECT count(*) FROM crawl.jobs)+new_count>cap.max_retained OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id)+new_count>site_limit
 OR (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased'))+new_count>cap.max_pending
 OR (SELECT count(*) FROM crawl.jobs WHERE origin_id=source_id AND state IN ('queued','leased'))+new_count>cap.max_per_origin) THEN RETURN jsonb_build_object('status','capacity'); END IF;
 FOREACH item IN ARRAY p_urls LOOP
  h:=sha256(convert_to(item,'UTF8'));
  IF EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=source_id AND d.url_hash=h AND (NOT d.allowed OR d.url<>item)) THEN ignored:=ignored+1;CONTINUE; END IF;
  SELECT j.id,j.url,j.sitemap_depth,j.state,j.due_at,j.sync_requested_at INTO job FROM crawl.jobs j WHERE j.origin_id=source_id AND j.url_hash=h FOR UPDATE;
  IF NOT FOUND THEN
   IF p_action='delete' THEN ignored:=ignored+1;CONTINUE; END IF;
   INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth,sync_requested_at) VALUES(source_id,item,h,80,stamp,0,stamp);
   queued:=queued+1;
  ELSIF job.url=item AND job.sitemap_depth=0 AND job.state='done' AND job.due_at>stamp AND (job.sync_requested_at IS NULL OR job.sync_requested_at<=stamp-interval '24 hours') THEN
   UPDATE crawl.jobs SET due_at=stamp,sync_requested_at=stamp WHERE id=job.id AND state='done';
   scheduled:=scheduled+1;
  ELSE ignored:=ignored+1;
  END IF;
 END LOOP;
 reply:=jsonb_build_object('status','ok','queued',queued,'scheduled',scheduled,'ignored',ignored,'replayed',false);
 IF p_protocol='native' THEN INSERT INTO workspace.sync_receipts(key_id,event_id,payload_hash,result,received_at) VALUES(k.id,p_event,payload,reply,stamp); END IF;
 RETURN reply;
END $$;
REVOKE ALL ON FUNCTION workspace.sync_receive(text,text,bytea,uuid,text,text[]) FROM PUBLIC;
ALTER FUNCTION workspace.sync_receive(text,text,bytea,uuid,text,text[]) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.prune_sync() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n bigint; m bigint;
BEGIN
 DELETE FROM workspace.sync_receipts r USING (SELECT key_id,event_id FROM workspace.sync_receipts WHERE received_at<clock_timestamp()-interval '7 days' ORDER BY received_at LIMIT 500 FOR UPDATE SKIP LOCKED) x WHERE r.key_id=x.key_id AND r.event_id=x.event_id;
 GET DIAGNOSTICS n=ROW_COUNT;
 DELETE FROM workspace.sync_keys k USING (SELECT id FROM workspace.sync_keys WHERE expires_at<clock_timestamp()-interval '7 days' ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED) x WHERE k.id=x.id;
 GET DIAGNOSTICS m=ROW_COUNT;RETURN n+m;
END $$;
REVOKE ALL ON FUNCTION workspace.prune_sync() FROM PUBLIC;
ALTER FUNCTION workspace.prune_sync() OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.sync_manage(bytea,uuid,uuid,text,bytea,text),workspace.sync_status(bytea,uuid,uuid),workspace.sync_receive(text,text,bytea,uuid,text,text[]) TO oly_workspace'; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_identity_retention') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.prune_sync() TO oly_identity_retention'; END IF;
END $$;
COMMIT;
