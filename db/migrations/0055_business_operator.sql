BEGIN;
-- Separate public projection; the paid API retains its existing richer view.
CREATE VIEW business.public_branches WITH(security_barrier=true) AS
 SELECT id,name,website,category,region,address,source,observed_at,search_vector
 FROM business.visible_branches;
REVOKE ALL ON business.public_branches FROM PUBLIC;

CREATE ROLE oly_business_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA business TO oly_business_gate;
GRANT SELECT,INSERT(label,rights_reference,approved_until),UPDATE(approved,approved_until,rights_reference) ON business.sources TO oly_business_gate;
GRANT USAGE ON SEQUENCE business.sources_id_seq TO oly_business_gate;
GRANT SELECT(id,source_id,active),UPDATE(active) ON business.branches TO oly_business_gate;
CREATE TABLE business.operator_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 source_id bigint NOT NULL REFERENCES business.sources(id),
 branch_id bigint REFERENCES business.branches(id),
 action text NOT NULL CHECK(action IN ('register','approve','revoke','hide_branch')),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 1024),
 actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX business_audit_source ON business.operator_audit(source_id,id DESC);
REVOKE ALL ON business.operator_audit FROM PUBLIC;
GRANT INSERT(source_id,branch_id,action,reason,actor) ON business.operator_audit TO oly_business_gate;
GRANT USAGE ON SEQUENCE business.operator_audit_id_seq TO oly_business_gate;
CREATE FUNCTION business.register_source(p_label text,p_rights text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v bigint;
BEGIN
 IF p_label IS NULL OR octet_length(btrim(p_label)) NOT BETWEEN 1 AND 160 OR p_rights IS NULL OR octet_length(btrim(p_rights)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid source'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,55);
 IF (SELECT count(*) FROM business.sources)>=1000 THEN RAISE EXCEPTION 'source capacity reached'; END IF;
 INSERT INTO business.sources(label,rights_reference,approved_until)
 VALUES(btrim(p_label),btrim(p_rights),clock_timestamp()) RETURNING id INTO v;
 INSERT INTO business.operator_audit(source_id,action,reason,actor) VALUES(v,'register',btrim(p_rights),session_user);
 RETURN v;
END $$;
REVOKE ALL ON FUNCTION business.register_source(text,text) FROM PUBLIC;
ALTER FUNCTION business.register_source(text,text) OWNER TO oly_business_gate;
CREATE FUNCTION business.review_source(p_id bigint,p_approved boolean,p_days integer,p_reason text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_id IS NULL OR p_id<1 OR p_approved IS NULL OR p_days IS NULL OR (p_approved AND p_days NOT BETWEEN 1 AND 365) OR (NOT p_approved AND p_days<>0)
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid review'; END IF;
 UPDATE business.sources SET approved=p_approved,
 approved_until=CASE WHEN p_approved THEN clock_timestamp()+p_days*interval '1 day' ELSE clock_timestamp() END,
 rights_reference=CASE WHEN p_approved THEN btrim(p_reason) ELSE rights_reference END
 WHERE id=p_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown source'; END IF;
 INSERT INTO business.operator_audit(source_id,action,reason,actor) VALUES(p_id,CASE WHEN p_approved THEN 'approve' ELSE 'revoke' END,btrim(p_reason),session_user);
END $$;
REVOKE ALL ON FUNCTION business.review_source(bigint,boolean,integer,text) FROM PUBLIC;
ALTER FUNCTION business.review_source(bigint,boolean,integer,text) OWNER TO oly_business_gate;
CREATE FUNCTION business.hide_branch(p_source bigint,p_branch bigint,p_reason text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_source IS NULL OR p_source<1 OR p_branch IS NULL OR p_branch<1 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'invalid hide'; END IF;
 PERFORM 1 FROM business.sources WHERE id=p_source FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown source'; END IF;
 UPDATE business.branches SET active=false WHERE id=p_branch AND source_id=p_source;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown branch'; END IF;
 INSERT INTO business.operator_audit(source_id,branch_id,action,reason,actor) VALUES(p_source,p_branch,'hide_branch',btrim(p_reason),session_user);
END $$;
REVOKE ALL ON FUNCTION business.hide_branch(bigint,bigint,text) FROM PUBLIC;
ALTER FUNCTION business.hide_branch(bigint,bigint,text) OWNER TO oly_business_gate;
COMMIT;
