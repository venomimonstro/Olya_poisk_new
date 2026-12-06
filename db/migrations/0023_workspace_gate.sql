BEGIN;
-- Narrow transactional API. The web-facing process gets EXECUTE only,
-- never direct membership/property table rights or the gate role itself.
CREATE ROLE oly_workspace_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA identity,workspace TO oly_workspace_gate;
GRANT SELECT(id,disabled_at,verified_at),UPDATE(verified_at) ON identity.accounts TO oly_workspace_gate;
GRANT SELECT(digest,account_id,expires_at,last_seen_at,revoked_at),UPDATE(last_seen_at) ON identity.sessions TO oly_workspace_gate;
GRANT SELECT,INSERT,UPDATE(name) ON workspace.projects TO oly_workspace_gate;
GRANT SELECT,INSERT,UPDATE(revoked_at) ON workspace.memberships TO oly_workspace_gate;
GRANT SELECT,INSERT,UPDATE(verified_at,verification_expires_at) ON workspace.properties TO oly_workspace_gate;
GRANT SELECT,INSERT,UPDATE(consumed_at) ON workspace.property_challenges TO oly_workspace_gate;
CREATE POLICY gate_project_read ON workspace.projects FOR SELECT TO oly_workspace_gate USING(true);
CREATE POLICY gate_project_insert ON workspace.projects FOR INSERT TO oly_workspace_gate WITH CHECK(true);
CREATE POLICY gate_project_lock ON workspace.projects FOR UPDATE TO oly_workspace_gate USING(true) WITH CHECK(false);
CREATE POLICY gate_membership_read ON workspace.memberships FOR SELECT TO oly_workspace_gate USING(true);
CREATE POLICY gate_membership_insert ON workspace.memberships FOR INSERT TO oly_workspace_gate WITH CHECK(role='owner' AND revoked_at IS NULL);
CREATE POLICY gate_membership_lock ON workspace.memberships FOR UPDATE TO oly_workspace_gate USING(true) WITH CHECK(false);
CREATE POLICY gate_property_read ON workspace.properties FOR SELECT TO oly_workspace_gate USING(true);
CREATE POLICY gate_property_insert ON workspace.properties FOR INSERT TO oly_workspace_gate WITH CHECK(verified_at IS NULL AND verification_expires_at IS NULL AND revoked_at IS NULL);
CREATE POLICY gate_property_update ON workspace.properties FOR UPDATE TO oly_workspace_gate USING(revoked_at IS NULL) WITH CHECK(revoked_at IS NULL);
CREATE POLICY gate_challenge_read ON workspace.property_challenges FOR SELECT TO oly_workspace_gate USING(true);
CREATE POLICY gate_challenge_insert ON workspace.property_challenges FOR INSERT TO oly_workspace_gate WITH CHECK(consumed_at IS NULL);
CREATE POLICY gate_challenge_update ON workspace.property_challenges FOR UPDATE TO oly_workspace_gate USING(true) WITH CHECK(true);

CREATE FUNCTION workspace.session_actor(p_session bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 IF octet_length(p_session) IS DISTINCT FROM 32 THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT a.id INTO actor FROM identity.sessions s JOIN identity.accounts a ON a.id=s.account_id
 WHERE s.digest=p_session AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
 AND s.last_seen_at>clock_timestamp()-interval '2 hours'
 AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL FOR SHARE OF s,a;
 IF actor IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN actor;
END $$;
REVOKE ALL ON FUNCTION workspace.session_actor(bytea) FROM PUBLIC;
ALTER FUNCTION workspace.session_actor(bytea) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.list_projects(p_session bytea)
RETURNS TABLE(project_id uuid,name text,role text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 RETURN QUERY SELECT p.id,p.name,m.role FROM workspace.memberships m
 JOIN workspace.projects p ON p.id=m.project_id
 WHERE m.account_id=actor AND m.revoked_at IS NULL ORDER BY p.created_at DESC,p.id LIMIT 100;
END $$;
REVOKE ALL ON FUNCTION workspace.list_projects(bytea) FROM PUBLIC;
ALTER FUNCTION workspace.list_projects(bytea) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.create_project(p_session bytea,p_id uuid,p_name text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 -- Serialize account-level project quota independently of read-side actor.
 SELECT account_id INTO actor FROM identity.sessions WHERE digest=p_session;
 IF actor IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM identity.accounts WHERE id=actor FOR UPDATE;
 IF workspace.session_actor(p_session) IS DISTINCT FROM actor THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 IF p_id IS NULL OR p_name IS NULL OR length(btrim(p_name)) NOT BETWEEN 1 AND 160 THEN RAISE EXCEPTION 'invalid project'; END IF;
 IF (SELECT count(*) FROM workspace.memberships WHERE account_id=actor AND role='owner' AND revoked_at IS NULL)>=20 THEN RAISE EXCEPTION 'project quota reached'; END IF;
 INSERT INTO workspace.projects(id,name) VALUES(p_id,btrim(p_name));
 INSERT INTO workspace.memberships(account_id,project_id,role) VALUES(actor,p_id,'owner');
 RETURN p_id;
END $$;
REVOKE ALL ON FUNCTION workspace.create_project(bytea,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.create_project(bytea,uuid,text) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.list_properties(p_session bytea,p_project uuid)
RETURNS TABLE(property_id uuid,origin text,verified boolean,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 IF NOT EXISTS(SELECT 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor AND m.revoked_at IS NULL) THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY SELECT p.id,p.origin,(p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp()),p.verification_expires_at
 FROM workspace.properties p WHERE p.project_id=p_project ORDER BY p.created_at,p.id LIMIT 100;
END $$;
REVOKE ALL ON FUNCTION workspace.list_properties(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.list_properties(bytea,uuid) OWNER TO oly_workspace_gate;

-- All challenge creation and completion use project -> membership ->
-- property -> challenge locks. Only owners can change property ownership.
CREATE FUNCTION workspace.issue_property_challenge(p_session bytea,p_project uuid,p_property uuid,p_challenge uuid,p_origin text,p_method text,p_digest bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; actual_property uuid; removed timestamptz;
BEGIN
 actor:=workspace.session_actor(p_session);
 IF p_origin IS NULL OR octet_length(p_origin)>512 OR p_origin !~ '^https://[a-z0-9.-]+$' OR p_method NOT IN ('dns','file') OR octet_length(p_digest) IS DISTINCT FROM 32 THEN RAISE EXCEPTION 'invalid property proof'; END IF;
 PERFORM 1 FROM workspace.projects WHERE id=p_project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.memberships WHERE project_id=p_project AND account_id=actor AND role='owner' AND revoked_at IS NULL FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT id,revoked_at INTO actual_property,removed FROM workspace.properties WHERE project_id=p_project AND origin=p_origin FOR UPDATE;
 IF actual_property IS NULL THEN
  IF (SELECT count(*) FROM workspace.properties WHERE project_id=p_project)>=20 THEN RAISE EXCEPTION 'property quota reached'; END IF;
  INSERT INTO workspace.properties(id,project_id,origin) VALUES(p_property,p_project,p_origin);
  actual_property:=p_property;
 ELSIF removed IS NOT NULL THEN
  RAISE EXCEPTION 'access denied' USING ERRCODE='42501';
 END IF;
 IF (SELECT count(*) FROM workspace.property_challenges WHERE property_id=actual_property AND created_at>clock_timestamp()-interval '24 hours')>=5 OR
 EXISTS(SELECT 1 FROM workspace.property_challenges WHERE property_id=actual_property AND created_at>clock_timestamp()-interval '60 seconds') THEN RAISE EXCEPTION 'challenge quota reached'; END IF;
 UPDATE workspace.property_challenges SET consumed_at=clock_timestamp() WHERE property_id=actual_property AND consumed_at IS NULL;
 INSERT INTO workspace.property_challenges(id,property_id,project_id,account_id,method,digest,expires_at)
 VALUES(p_challenge,actual_property,p_project,actor,p_method,p_digest,clock_timestamp()+interval '24 hours');
 RETURN actual_property;
END $$;
REVOKE ALL ON FUNCTION workspace.issue_property_challenge(bytea,uuid,uuid,uuid,text,text,bytea) FROM PUBLIC;
ALTER FUNCTION workspace.issue_property_challenge(bytea,uuid,uuid,uuid,text,text,bytea) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.load_property_challenge(p_session bytea,p_id uuid)
RETURNS TABLE(project_id uuid,property_id uuid,origin text,method text,digest bytea,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 RETURN QUERY SELECT c.project_id,c.property_id,p.origin,c.method,c.digest,c.expires_at
 FROM workspace.property_challenges c JOIN workspace.properties p ON p.id=c.property_id AND p.project_id=c.project_id
 JOIN workspace.memberships m ON m.project_id=c.project_id AND m.account_id=actor
 WHERE c.id=p_id AND c.account_id=actor AND c.consumed_at IS NULL AND c.expires_at>clock_timestamp()
 AND p.revoked_at IS NULL AND m.role='owner' AND m.revoked_at IS NULL;
END $$;
REVOKE ALL ON FUNCTION workspace.load_property_challenge(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.load_property_challenge(bytea,uuid) OWNER TO oly_workspace_gate;

-- Only trusted proof service may call this function after a real DNS/file
-- check. Runtime proof verification is not delegated to an HTTP client.
CREATE FUNCTION workspace.confirm_property_challenge(p_session bytea,p_id uuid,p_digest bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; project uuid; property uuid; actual uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 SELECT c.project_id,c.property_id INTO project,property FROM workspace.property_challenges c WHERE c.id=p_id AND c.account_id=actor;
 IF property IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.projects WHERE id=project FOR UPDATE;
 PERFORM 1 FROM workspace.memberships WHERE project_id=project AND account_id=actor AND role='owner' AND revoked_at IS NULL FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.properties WHERE id=property AND project_id=project AND revoked_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 UPDATE workspace.property_challenges SET consumed_at=clock_timestamp()
 WHERE id=p_id AND account_id=actor AND property_id=property AND project_id=project
 AND digest=p_digest AND consumed_at IS NULL AND expires_at>clock_timestamp() RETURNING property_id INTO actual;
 IF actual IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 UPDATE workspace.properties SET verified_at=clock_timestamp(),verification_expires_at=clock_timestamp()+interval '30 days' WHERE id=actual;
 RETURN actual;
END $$;
REVOKE ALL ON FUNCTION workspace.confirm_property_challenge(bytea,uuid,bytea) FROM PUBLIC;
ALTER FUNCTION workspace.confirm_property_challenge(bytea,uuid,bytea) OWNER TO oly_workspace_gate;
COMMIT;
