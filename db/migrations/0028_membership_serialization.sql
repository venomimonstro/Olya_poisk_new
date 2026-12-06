BEGIN;
CREATE OR REPLACE FUNCTION workspace.accept_invitation(p_session bytea,p_digest bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; project uuid; address text; invited_role text;
BEGIN
 -- Serialize account-wide membership cap with project creation and other
 -- acceptances. Acquire the account lock before session_actor takes SHARE.
 SELECT s.account_id INTO actor FROM identity.sessions s WHERE s.digest=p_session;
 IF actor IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM identity.accounts a WHERE a.id=actor FOR UPDATE;
 IF workspace.session_actor(p_session) IS DISTINCT FROM actor THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 IF octet_length(p_digest) IS DISTINCT FROM 32 THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT a.email INTO address FROM identity.accounts a WHERE a.id=actor;
 SELECT i.project_id INTO project FROM workspace.invitations i WHERE i.digest=p_digest AND i.email=address;
 IF project IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.projects p WHERE p.id=project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT i.role INTO invited_role FROM workspace.invitations i
 WHERE i.project_id=project AND i.email=address AND i.digest=p_digest AND i.consumed_at IS NULL AND i.expires_at>clock_timestamp()
 AND EXISTS(SELECT 1 FROM workspace.memberships m JOIN identity.accounts a ON a.id=m.account_id WHERE m.project_id=project AND m.account_id=i.issued_by AND m.role='owner' AND m.revoked_at IS NULL AND a.disabled_at IS NULL) FOR UPDATE;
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
CREATE OR REPLACE FUNCTION workspace.create_project(p_session bytea,p_id uuid,p_name text) RETURNS uuid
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
 IF (SELECT count(*) FROM workspace.memberships WHERE account_id=actor AND revoked_at IS NULL)>=100 THEN RAISE EXCEPTION 'membership capacity reached'; END IF;
 INSERT INTO workspace.projects(id,name) VALUES(p_id,btrim(p_name));
 INSERT INTO workspace.memberships(account_id,project_id,role) VALUES(actor,p_id,'owner');
 RETURN p_id;
END $$;
COMMIT;
