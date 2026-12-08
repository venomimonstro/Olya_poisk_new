BEGIN;
-- Only metadata for successfully admitted archive hints, never archived bodies.
CREATE TABLE crawl.archive_provenance(
 job_id bigint PRIMARY KEY,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 policy_version bigint NOT NULL CHECK(policy_version>0),
 capture_at timestamptz NOT NULL,
 archive_path text NOT NULL CHECK(octet_length(archive_path) BETWEEN 1 AND 512),
 archive_offset bigint NOT NULL CHECK(archive_offset BETWEEN 0 AND 1099511627776),
 archive_length integer NOT NULL CHECK(archive_length BETWEEN 1 AND 16777216),
 archive_digest text NOT NULL CHECK(archive_digest ~ '^[A-Z2-7]{32}$'),
 input_sha256 text NOT NULL CHECK(input_sha256 ~ '^[a-f0-9]{64}$'),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 1024),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 actor text NOT NULL,
 withdrawn_at timestamptz,
 withdrawal_reason text CHECK(octet_length(withdrawal_reason) BETWEEN 1 AND 1024),
 CHECK((withdrawn_at IS NULL)=(withdrawal_reason IS NULL))
);
CREATE INDEX archive_provenance_batch ON crawl.archive_provenance(origin_id,input_sha256,job_id) WHERE withdrawn_at IS NULL;
CREATE INDEX archive_provenance_origin ON crawl.archive_provenance(origin_id,recorded_at DESC);
REVOKE ALL ON crawl.archive_provenance FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE(withdrawn_at,withdrawal_reason) ON crawl.archive_provenance TO oly_source_gate;
-- DELETE restricted to the reviewed, unclaimed archive withdrawal function;
-- UPDATE(due_at) permits its row locks only within the NOLOGIN gate.
GRANT DELETE,UPDATE(due_at) ON crawl.jobs TO oly_source_gate;
GRANT UPDATE(http_next_at) ON crawl.origins TO oly_source_gate;
CREATE FUNCTION crawl.import_archive(p_id bigint,p_version bigint,p_scope text,p_sha text,p_rows jsonb,p_reason text) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o crawl.origins%ROWTYPE; row record; state text; actual bigint; captured timestamptz; queued integer:=0; known integer:=0;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' OR p_id IS NULL OR p_id<1 OR p_version IS NULL OR p_version<1 OR p_scope IS NULL
 OR p_sha IS NULL OR p_sha !~ '^[a-f0-9]{64}$' OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 OR p_rows IS NULL OR jsonb_typeof(p_rows)<>'array' OR octet_length(p_rows::text)>65536 OR jsonb_array_length(p_rows) NOT BETWEEN 1 AND 20 THEN RAISE EXCEPTION 'invalid archive batch'; END IF;
 PERFORM 1 FROM crawl.capacity WHERE singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 SELECT * INTO o FROM crawl.origins WHERE id=p_id FOR SHARE;
 IF NOT FOUND OR o.origin<>p_scope OR o.policy_version<>p_version OR NOT o.allowed OR NOT o.index_approved THEN RAISE EXCEPTION 'archive source not approved'; END IF;
 IF (SELECT count(*) FROM crawl.archive_provenance)+jsonb_array_length(p_rows)>100000 THEN RAISE EXCEPTION 'archive audit capacity reached'; END IF;
 IF (SELECT count(DISTINCT x->>'url') FROM jsonb_array_elements(p_rows) x)<>jsonb_array_length(p_rows) THEN RAISE EXCEPTION 'duplicate archive URL'; END IF;
 FOR row IN SELECT * FROM jsonb_to_recordset(p_rows) AS x(url text,"timestamp" text,filename text,"offset" bigint,"length" integer,digest text) LOOP
  IF row.url IS NULL OR row."timestamp" IS NULL OR row."timestamp" !~ '^[0-9]{14}$' OR row.filename IS NULL OR octet_length(row.filename)>512
   OR row.filename !~ '^crawl-data/CC-MAIN-[0-9]{4}-[0-9]{2}/segments/[0-9]+[.][0-9]+/warc/[A-Za-z0-9._-]+[.]warc[.]gz$'
   OR row."offset" IS NULL OR row."offset" NOT BETWEEN 0 AND 1099511627776 OR row."length" IS NULL OR row."length" NOT BETWEEN 1 AND 16777216
   OR row.digest IS NULL OR row.digest !~ '^[A-Z2-7]{32}$' THEN RAISE EXCEPTION 'invalid archive provenance'; END IF;
  captured:=make_timestamptz(substring(row."timestamp",1,4)::integer,substring(row."timestamp",5,2)::integer,substring(row."timestamp",7,2)::integer,substring(row."timestamp",9,2)::integer,substring(row."timestamp",11,2)::integer,substring(row."timestamp",13,2)::integer,'UTC');
  IF to_char(captured AT TIME ZONE 'UTC','YYYYMMDDHH24MISS')<>row."timestamp" OR captured>clock_timestamp() OR captured<clock_timestamp()-interval '90 days' THEN RAISE EXCEPTION 'stale archive capture'; END IF;
  state:=crawl.seed_source(p_id,p_version,row.url,'page',btrim(p_reason));
  IF state='already_known' THEN known:=known+1;CONTINUE; END IF;
  IF state<>'queued' THEN RAISE EXCEPTION 'archive admission failed'; END IF;
  SELECT j.id INTO actual FROM crawl.jobs j WHERE j.origin_id=p_id AND j.url_hash=sha256(convert_to(row.url,'UTF8')) AND j.url=row.url;
  IF actual IS NULL THEN RAISE EXCEPTION 'missing admitted job'; END IF;
  INSERT INTO crawl.archive_provenance(job_id,origin_id,policy_version,capture_at,archive_path,archive_offset,archive_length,archive_digest,input_sha256,reason,actor)
  VALUES(actual,p_id,p_version,captured,row.filename,row."offset",row."length",row.digest,p_sha,btrim(p_reason),session_user);
  queued:=queued+1;
 END LOOP;
 RETURN jsonb_build_object('queued',queued,'known',known);
END $$;
REVOKE ALL ON FUNCTION crawl.import_archive(bigint,bigint,text,text,jsonb,text) FROM PUBLIC;
ALTER FUNCTION crawl.import_archive(bigint,bigint,text,text,jsonb,text) OWNER TO oly_source_gate;
CREATE FUNCTION crawl.withdraw_archive(p_id bigint,p_version bigint,p_sha text,p_reason text) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n integer:=0; rec record;
BEGIN
 IF p_id IS NULL OR p_id<1 OR p_version IS NULL OR p_version<1 OR p_sha IS NULL OR p_sha !~ '^[a-f0-9]{64}$' OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid archive withdrawal'; END IF;
 PERFORM 1 FROM crawl.capacity WHERE singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'capacity unavailable'; END IF;
 PERFORM 1 FROM crawl.origins WHERE id=p_id AND policy_version=p_version FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'origin version changed'; END IF;
 FOR rec IN SELECT a.job_id FROM crawl.archive_provenance a
 JOIN crawl.jobs j ON j.id=a.job_id AND j.origin_id=a.origin_id
 WHERE a.origin_id=p_id AND a.input_sha256=p_sha AND a.withdrawn_at IS NULL
 AND j.state='queued' AND j.generation=0 AND j.attempts=0 AND j.lease_token IS NULL
 AND j.webmaster_requested_at IS NULL AND j.webmaster_submitted_at IS NULL AND j.sync_requested_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash)
 ORDER BY j.id LIMIT 20 FOR UPDATE OF j LOOP
  DELETE FROM crawl.jobs WHERE id=rec.job_id AND state='queued' AND generation=0 AND attempts=0;
  IF NOT FOUND THEN RAISE EXCEPTION 'archive job changed'; END IF;
  UPDATE crawl.archive_provenance SET withdrawn_at=clock_timestamp(),withdrawal_reason=btrim(p_reason) WHERE job_id=rec.job_id;
  n:=n+1;
 END LOOP;
 RETURN n;
END $$;
REVOKE ALL ON FUNCTION crawl.withdraw_archive(bigint,bigint,text,text) FROM PUBLIC;
ALTER FUNCTION crawl.withdraw_archive(bigint,bigint,text,text) OWNER TO oly_source_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION crawl.import_archive(bigint,bigint,text,text,jsonb,text),crawl.withdraw_archive(bigint,bigint,text,text) TO oly_source_admin'; END IF;
END $$;
COMMIT;
