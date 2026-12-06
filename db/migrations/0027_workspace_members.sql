BEGIN;
CREATE TABLE workspace.invitations(
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 email text NOT NULL CHECK(length(email) BETWEEN 8 AND 254 AND email=lower(email)),
 role text NOT NULL CHECK(role IN ('seo','analyst','developer','finance','viewer')),
 digest bytea NOT NULL UNIQUE CHECK(octet_length(digest)=32),
 issued_by uuid NOT NULL REFERENCES identity.accounts(id),
 issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 PRIMARY KEY(project_id,email)
);
ALTER TABLE workspace.invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.invitations FORCE ROW LEVEL SECURITY;
CREATE POLICY gate_invite ON workspace.invitations TO oly_workspace_gate USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE(role,digest,issued_by,issued_at,expires_at,consumed_at) ON workspace.invitations TO oly_workspace_gate;
GRANT SELECT(email) ON identity.accounts TO oly_workspace_gate;
GRANT UPDATE(role) ON workspace.memberships TO oly_workspace_gate;
DROP POLICY gate_membership_insert ON workspace.memberships;
CREATE POLICY gate_membership_insert ON workspace.memberships FOR INSERT TO oly_workspace_gate WITH CHECK(revoked_at IS NULL);
CREATE POLICY gate_membership_change ON workspace.memberships FOR UPDATE TO oly_workspace_gate
 USING(role<>'owner') WITH CHECK(role<>'owner');
CREATE FUNCTION workspace.team_owner(p_session bytea,p_project uuid) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 PERFORM 1 FROM workspace.projects p WHERE p.id=p_project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor AND m.role='owner' AND m.revoked_at IS NULL FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN actor;
END $$;
REVOKE ALL ON FUNCTION workspace.team_owner(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.team_owner(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.invite_member(p_session bytea,p_project uuid,p_email text,p_role text,p_digest bytea) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 IF p_email IS NULL OR length(p_email)>254 OR p_email !~ '^[a-z0-9][a-z0-9._-]{0,62}@mail[.]ru$' OR
 p_role IS NULL OR p_role NOT IN ('seo','analyst','developer','finance','viewer') OR octet_length(p_digest) IS DISTINCT FROM 32
 THEN RAISE EXCEPTION 'invalid invitation'; END IF;
 IF EXISTS(SELECT 1 FROM identity.accounts a JOIN workspace.memberships m ON m.account_id=a.id WHERE a.email=p_email AND m.project_id=p_project AND m.revoked_at IS NULL) THEN RAISE EXCEPTION 'already a member'; END IF;
 IF NOT EXISTS(SELECT 1 FROM workspace.invitations i WHERE i.project_id=p_project AND i.email=p_email) AND
 (SELECT count(*) FROM workspace.invitations i WHERE i.project_id=p_project)>=100 THEN RAISE EXCEPTION 'invitation capacity reached'; END IF;
 INSERT INTO workspace.invitations(project_id,email,role,digest,issued_by,expires_at)
 VALUES(p_project,p_email,p_role,p_digest,actor,clock_timestamp()+interval '24 hours')
 ON CONFLICT(project_id,email) DO UPDATE SET role=excluded.role,digest=excluded.digest,issued_by=excluded.issued_by,
 issued_at=clock_timestamp(),expires_at=excluded.expires_at,consumed_at=NULL
 WHERE workspace.invitations.issued_at<=clock_timestamp()-interval '60 seconds';
 IF NOT FOUND THEN RAISE EXCEPTION 'invitation cooldown'; END IF;
END $$;
REVOKE ALL ON FUNCTION workspace.invite_member(bytea,uuid,text,text,bytea) FROM PUBLIC;
ALTER FUNCTION workspace.invite_member(bytea,uuid,text,text,bytea) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.accept_invitation(p_session bytea,p_digest bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; project uuid; address text; invited_role text;
BEGIN
 actor:=workspace.session_actor(p_session);
 IF octet_length(p_digest) IS DISTINCT FROM 32 THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT a.email INTO address FROM identity.accounts a WHERE a.id=actor;
 SELECT i.project_id INTO project FROM workspace.invitations i WHERE i.digest=p_digest AND i.email=address;
 IF project IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.projects p WHERE p.id=project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT i.role INTO invited_role FROM workspace.invitations i
 WHERE i.project_id=project AND i.email=address AND i.digest=p_digest AND i.consumed_at IS NULL AND i.expires_at>clock_timestamp() FOR UPDATE;
 IF invited_role IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 IF EXISTS(SELECT 1 FROM workspace.memberships m WHERE m.project_id=project AND m.account_id=actor AND m.revoked_at IS NULL) THEN RAISE EXCEPTION 'already a member'; END IF;
 IF (SELECT count(*) FROM workspace.memberships m WHERE m.project_id=project AND m.revoked_at IS NULL)>=20 OR
 (SELECT count(*) FROM workspace.memberships m WHERE m.account_id=actor AND m.revoked_at IS NULL)>=100 THEN RAISE EXCEPTION 'membership capacity reached'; END IF;
 INSERT INTO workspace.memberships(account_id,project_id,role) VALUES(actor,project,invited_role)
 ON CONFLICT(account_id,project_id) DO UPDATE SET role=excluded.role,revoked_at=NULL
 WHERE workspace.memberships.role<>'owner' AND workspace.memberships.revoked_at IS NOT NULL;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 UPDATE workspace.invitations i SET consumed_at=clock_timestamp() WHERE i.project_id=project AND i.email=address AND i.digest=p_digest;
 RETURN project;
END $$;
REVOKE ALL ON FUNCTION workspace.accept_invitation(bytea,bytea) FROM PUBLIC;
ALTER FUNCTION workspace.accept_invitation(bytea,bytea) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.list_team(p_session bytea,p_project uuid)
RETURNS TABLE(account_id uuid,email text,role text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT m.account_id,a.email,m.role FROM workspace.memberships m JOIN identity.accounts a ON a.id=m.account_id
 WHERE m.project_id=p_project AND m.revoked_at IS NULL ORDER BY m.role,a.email LIMIT 20;
END $$;
REVOKE ALL ON FUNCTION workspace.list_team(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.list_team(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.change_member(p_session bytea,p_project uuid,p_member uuid,p_role text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 IF p_member=actor OR p_role IS NULL OR p_role NOT IN ('seo','analyst','developer','finance','viewer','revoke') THEN RAISE EXCEPTION 'invalid member change'; END IF;
 UPDATE workspace.memberships m SET role=CASE WHEN p_role='revoke' THEN m.role ELSE p_role END,
 revoked_at=CASE WHEN p_role='revoke' THEN clock_timestamp() ELSE NULL END
 WHERE m.project_id=p_project AND m.account_id=p_member AND m.role<>'owner' AND m.revoked_at IS NULL;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 IF p_role='revoke' THEN
  UPDATE workspace.invitations i SET consumed_at=clock_timestamp()
  FROM identity.accounts a WHERE a.id=p_member AND i.project_id=p_project AND i.email=a.email AND i.consumed_at IS NULL;
 END IF;
END $$;
REVOKE ALL ON FUNCTION workspace.change_member(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.change_member(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
COMMIT;
