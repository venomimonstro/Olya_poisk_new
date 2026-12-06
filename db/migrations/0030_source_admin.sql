BEGIN;
CREATE ROLE oly_source_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl,corpus TO oly_source_gate;
GRANT SELECT ON crawl.origins TO oly_source_gate;
GRANT INSERT(origin) ON crawl.origins TO oly_source_gate;
GRANT UPDATE(allowed,index_approved,discovery_limit,policy_version) ON crawl.origins TO oly_source_gate;
GRANT USAGE ON SEQUENCE crawl.origins_id_seq TO oly_source_gate;
-- Existing policy trigger must be able to advance the exclusion barrier.
GRANT SELECT(singleton,version),UPDATE(version) ON corpus.publication_clock TO oly_source_gate;
CREATE TABLE crawl.source_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 action text NOT NULL CHECK(action IN ('register','policy')),
 before_version bigint,
 after_version bigint NOT NULL,
 allowed boolean NOT NULL,
 index_approved boolean NOT NULL,
 discovery_limit integer NOT NULL,
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 1024),
 actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX source_audit_origin ON crawl.source_audit(origin_id,id DESC);
REVOKE ALL ON crawl.source_audit FROM PUBLIC;
GRANT INSERT(origin_id,action,before_version,after_version,allowed,index_approved,discovery_limit,reason,actor) ON crawl.source_audit TO oly_source_gate;
GRANT USAGE ON SEQUENCE crawl.source_audit_id_seq TO oly_source_gate;
CREATE FUNCTION crawl.register_source(p_origin text,p_reason text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v_id bigint;
BEGIN
 IF p_origin IS NULL OR octet_length(p_origin)>512 OR p_origin !~ '^https?://[a-z0-9.-]+$'
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 THEN RAISE EXCEPTION 'invalid source'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 IF (SELECT count(*) FROM crawl.origins)>=100000 THEN RAISE EXCEPTION 'source capacity reached'; END IF;
 INSERT INTO crawl.origins(origin) VALUES(p_origin) RETURNING id INTO v_id;
 INSERT INTO crawl.source_audit(origin_id,action,after_version,allowed,index_approved,discovery_limit,reason,actor)
 VALUES(v_id,'register',1,false,false,50,btrim(p_reason),session_user);
 RETURN v_id;
END $$;
REVOKE ALL ON FUNCTION crawl.register_source(text,text) FROM PUBLIC;
ALTER FUNCTION crawl.register_source(text,text) OWNER TO oly_source_gate;
CREATE FUNCTION crawl.set_source_policy(p_id bigint,p_expected bigint,p_approved boolean,p_limit integer,p_reason text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old_version bigint;new_version bigint;
BEGIN
 IF p_id IS NULL OR p_expected IS NULL OR p_expected<1 OR p_approved IS NULL OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 2000
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 THEN RAISE EXCEPTION 'invalid source policy'; END IF;
 SELECT policy_version INTO old_version FROM crawl.origins WHERE id=p_id FOR UPDATE;
 IF old_version IS DISTINCT FROM p_expected THEN RAISE EXCEPTION 'source version conflict'; END IF;
 -- A discovery-limit-only edit does not invalidate existing content; a
 -- change of either permission is fenced by the existing origin trigger.
 UPDATE crawl.origins SET allowed=p_approved,index_approved=p_approved,discovery_limit=p_limit
 WHERE id=p_id RETURNING policy_version INTO new_version;
 INSERT INTO crawl.source_audit(origin_id,action,before_version,after_version,allowed,index_approved,discovery_limit,reason,actor)
 VALUES(p_id,'policy',old_version,new_version,p_approved,p_approved,p_limit,btrim(p_reason),session_user);
 RETURN new_version;
END $$;
REVOKE ALL ON FUNCTION crawl.set_source_policy(bigint,bigint,boolean,integer,text) FROM PUBLIC;
ALTER FUNCTION crawl.set_source_policy(bigint,bigint,boolean,integer,text) OWNER TO oly_source_gate;
COMMIT;
