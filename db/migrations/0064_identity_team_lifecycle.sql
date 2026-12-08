BEGIN;
ALTER TABLE identity.sessions ADD COLUMN public_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;
CREATE TABLE identity.security_events(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 account_id uuid NOT NULL REFERENCES identity.accounts(id),
 action text NOT NULL CHECK(action IN ('session_created','session_revoked')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX security_events_account ON identity.security_events(account_id,id DESC);
CREATE INDEX security_events_age ON identity.security_events(recorded_at,id);
REVOKE ALL ON identity.security_events FROM PUBLIC;
CREATE ROLE oly_identity_audit_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA identity TO oly_identity_audit_gate;
GRANT INSERT ON identity.security_events TO oly_identity_audit_gate;
GRANT USAGE ON SEQUENCE identity.security_events_id_seq TO oly_identity_audit_gate;
CREATE FUNCTION identity.audit_session() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN INSERT INTO identity.security_events(account_id,action) VALUES(NEW.account_id,'session_created');
 ELSIF OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN INSERT INTO identity.security_events(account_id,action) VALUES(NEW.account_id,'session_revoked'); END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION identity.audit_session() FROM PUBLIC;
ALTER FUNCTION identity.audit_session() OWNER TO oly_identity_audit_gate;
CREATE TRIGGER session_security_audit AFTER INSERT OR UPDATE OF revoked_at ON identity.sessions FOR EACH ROW EXECUTE FUNCTION identity.audit_session();

CREATE TABLE workspace.team_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 actor uuid NOT NULL REFERENCES identity.accounts(id),
 subject uuid REFERENCES identity.accounts(id),
 action text NOT NULL CHECK(action IN ('project_created','invited','accepted','role_changed','revoked','invite_canceled','transfer_offered','transfer_canceled','transferred')),
 role text CHECK(role IN ('owner','seo','analyst','developer','finance','viewer')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX team_audit_project ON workspace.team_audit(project_id,id DESC);
CREATE INDEX team_audit_age ON workspace.team_audit(recorded_at,id);
REVOKE ALL ON workspace.team_audit FROM PUBLIC;
GRANT SELECT,INSERT,DELETE ON workspace.team_audit TO oly_workspace_gate;
GRANT USAGE ON SEQUENCE workspace.team_audit_id_seq TO oly_workspace_gate;
GRANT DELETE ON workspace.invitations TO oly_workspace_gate;
CREATE POLICY gate_invite_delete ON workspace.invitations FOR DELETE TO oly_workspace_gate USING(true);
-- Preserve exactly one active owner; the transfer API changes the old owner
-- to viewer before promoting the consenting member in the same transaction.
CREATE UNIQUE INDEX project_one_active_owner ON workspace.memberships(project_id) WHERE role='owner' AND revoked_at IS NULL;
CREATE POLICY gate_transfer_owner ON workspace.memberships FOR UPDATE TO oly_workspace_gate USING(revoked_at IS NULL) WITH CHECK(revoked_at IS NULL);
CREATE INDEX invitations_expiry_retention ON workspace.invitations(expires_at);
CREATE TABLE workspace.owner_transfers(
 project_id uuid PRIMARY KEY REFERENCES workspace.projects(id),
 from_account uuid NOT NULL REFERENCES identity.accounts(id),
 to_account uuid NOT NULL REFERENCES identity.accounts(id),
 issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 CHECK(from_account<>to_account)
);
CREATE INDEX owner_transfers_expiry_retention ON workspace.owner_transfers(expires_at);
REVOKE ALL ON workspace.owner_transfers FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE,DELETE ON workspace.owner_transfers TO oly_workspace_gate;
CREATE FUNCTION workspace.pending_invites(p_session bytea,p_project uuid)
RETURNS TABLE(email text,role text,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT i.email,i.role,i.expires_at FROM workspace.invitations i WHERE i.project_id=p_project AND i.consumed_at IS NULL AND i.expires_at>clock_timestamp() ORDER BY i.issued_at DESC LIMIT 100;
END $$;
REVOKE ALL ON FUNCTION workspace.pending_invites(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.pending_invites(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.cancel_invite(p_session bytea,p_project uuid,p_email text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 UPDATE workspace.invitations i SET consumed_at=clock_timestamp() WHERE i.project_id=p_project AND i.email=p_email AND i.consumed_at IS NULL AND i.expires_at>clock_timestamp();
 IF NOT FOUND THEN RAISE EXCEPTION 'invitation unavailable'; END IF;
 INSERT INTO workspace.team_audit(project_id,actor,action) VALUES(p_project,actor,'invite_canceled');
END $$;
REVOKE ALL ON FUNCTION workspace.cancel_invite(bytea,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.cancel_invite(bytea,uuid,text) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.offer_transfer(p_session bytea,p_project uuid,p_member uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 IF p_member IS NULL OR p_member=actor OR NOT EXISTS(SELECT 1 FROM workspace.memberships m JOIN identity.accounts a ON a.id=m.account_id WHERE m.project_id=p_project AND m.account_id=p_member AND m.role<>'owner' AND m.revoked_at IS NULL AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL) THEN RAISE EXCEPTION 'member unavailable'; END IF;
 INSERT INTO workspace.owner_transfers(project_id,from_account,to_account,expires_at) VALUES(p_project,actor,p_member,clock_timestamp()+interval '24 hours')
 ON CONFLICT(project_id) DO UPDATE SET from_account=excluded.from_account,to_account=excluded.to_account,issued_at=clock_timestamp(),expires_at=excluded.expires_at
 WHERE workspace.owner_transfers.issued_at<=clock_timestamp()-interval '60 seconds';
 IF NOT FOUND THEN RAISE EXCEPTION 'transfer cooldown'; END IF;
 INSERT INTO workspace.team_audit(project_id,actor,subject,action) VALUES(p_project,actor,p_member,'transfer_offered');
END $$;
REVOKE ALL ON FUNCTION workspace.offer_transfer(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.offer_transfer(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.cancel_transfer(p_session bytea,p_project uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 DELETE FROM workspace.owner_transfers WHERE project_id=p_project;
 IF NOT FOUND THEN RAISE EXCEPTION 'transfer unavailable'; END IF;
 INSERT INTO workspace.team_audit(project_id,actor,action) VALUES(p_project,actor,'transfer_canceled');
END $$;
REVOKE ALL ON FUNCTION workspace.cancel_transfer(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.cancel_transfer(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.transfer_status(p_session bytea,p_project uuid)
RETURNS TABLE(member_id uuid,expires_at timestamptz,can_accept boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 RETURN QUERY SELECT t.to_account,t.expires_at,t.to_account=actor FROM workspace.owner_transfers t
 JOIN workspace.memberships m ON m.project_id=t.project_id AND m.account_id=actor AND m.revoked_at IS NULL
 JOIN workspace.memberships owner_m ON owner_m.project_id=t.project_id AND owner_m.account_id=t.from_account AND owner_m.role='owner' AND owner_m.revoked_at IS NULL
 WHERE t.project_id=p_project AND t.expires_at>clock_timestamp() AND (m.role='owner' OR t.to_account=actor);
END $$;
REVOKE ALL ON FUNCTION workspace.transfer_status(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.transfer_status(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.accept_transfer(p_session bytea,p_project uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; previous uuid;
BEGIN
 SELECT s.account_id INTO actor FROM identity.sessions s WHERE s.digest=p_session;
 IF actor IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM identity.accounts a WHERE a.id=actor FOR UPDATE;
 IF workspace.session_actor(p_session) IS DISTINCT FROM actor THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.projects WHERE id=p_project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT t.from_account INTO previous FROM workspace.owner_transfers t WHERE t.project_id=p_project AND t.to_account=actor AND t.expires_at>clock_timestamp() AND EXISTS(SELECT 1 FROM identity.accounts a WHERE a.id=t.from_account AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL) FOR UPDATE;
 IF previous IS NULL OR NOT EXISTS(SELECT 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor AND m.role<>'owner' AND m.revoked_at IS NULL)
 OR (SELECT count(*) FROM workspace.memberships m WHERE m.account_id=actor AND m.role='owner' AND m.revoked_at IS NULL)>=20 THEN RAISE EXCEPTION 'transfer unavailable'; END IF;
 UPDATE workspace.memberships SET role='viewer' WHERE project_id=p_project AND account_id=previous AND role='owner' AND revoked_at IS NULL;
 IF NOT FOUND THEN RAISE EXCEPTION 'owner changed'; END IF;
 UPDATE workspace.memberships SET role='owner' WHERE project_id=p_project AND account_id=actor AND role<>'owner' AND revoked_at IS NULL;
 IF NOT FOUND THEN RAISE EXCEPTION 'member changed'; END IF;
 UPDATE workspace.invitations SET consumed_at=clock_timestamp() WHERE project_id=p_project AND consumed_at IS NULL;
 DELETE FROM workspace.owner_transfers WHERE project_id=p_project;
 INSERT INTO workspace.team_audit(project_id,actor,subject,action,role) VALUES(p_project,actor,previous,'transferred','owner');
END $$;
REVOKE ALL ON FUNCTION workspace.accept_transfer(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.accept_transfer(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.team_events(p_session bytea,p_project uuid)
RETURNS TABLE(action text,actor uuid,subject uuid,role text,recorded_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT a.action,a.actor,a.subject,a.role,a.recorded_at FROM workspace.team_audit a WHERE a.project_id=p_project ORDER BY a.id DESC LIMIT 50;
END $$;
REVOKE ALL ON FUNCTION workspace.team_events(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.team_events(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.prune_team() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n bigint; a bigint;
BEGIN
 DELETE FROM workspace.invitations i USING (SELECT project_id,email FROM workspace.invitations WHERE expires_at<clock_timestamp()-interval '7 days' ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED) x WHERE i.project_id=x.project_id AND i.email=x.email;
 GET DIAGNOSTICS n=ROW_COUNT;
 DELETE FROM workspace.owner_transfers t USING (SELECT project_id FROM workspace.owner_transfers WHERE expires_at<clock_timestamp()-interval '7 days' ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED) x WHERE t.project_id=x.project_id;
 GET DIAGNOSTICS a=ROW_COUNT;n:=n+a;
 DELETE FROM workspace.team_audit t USING (SELECT id FROM workspace.team_audit WHERE recorded_at<clock_timestamp()-interval '180 days' ORDER BY recorded_at,id LIMIT 500) x WHERE t.id=x.id;
 GET DIAGNOSTICS a=ROW_COUNT;RETURN n+a;
END $$;
REVOKE ALL ON FUNCTION workspace.prune_team() FROM PUBLIC;
ALTER FUNCTION workspace.prune_team() OWNER TO oly_workspace_gate;
CREATE OR REPLACE FUNCTION workspace.invite_member(p_session bytea,p_project uuid,p_email text,p_role text,p_digest bytea) RETURNS void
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
 INSERT INTO workspace.team_audit(project_id,actor,action,role) VALUES(p_project,actor,'invited',p_role);
END $$;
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
 INSERT INTO workspace.team_audit(project_id,actor,subject,action,role) VALUES(project,actor,actor,'accepted',invited_role);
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
 INSERT INTO workspace.team_audit(project_id,actor,subject,action,role) VALUES(p_id,actor,actor,'project_created','owner');
 RETURN p_id;
END $$;
CREATE OR REPLACE FUNCTION workspace.change_member(p_session bytea,p_project uuid,p_member uuid,p_role text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.team_owner(p_session,p_project);
 IF p_member=actor OR p_role IS NULL OR p_role NOT IN ('seo','analyst','developer','finance','viewer','revoke') THEN RAISE EXCEPTION 'invalid member change'; END IF;
 UPDATE workspace.memberships m SET role=CASE WHEN p_role='revoke' THEN m.role ELSE p_role END,
 revoked_at=CASE WHEN p_role='revoke' THEN clock_timestamp() ELSE NULL END
 WHERE m.project_id=p_project AND m.account_id=p_member AND m.role<>'owner' AND m.revoked_at IS NULL;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 INSERT INTO workspace.team_audit(project_id,actor,subject,action,role) VALUES(p_project,actor,p_member,CASE WHEN p_role='revoke' THEN 'revoked' ELSE 'role_changed' END,CASE WHEN p_role='revoke' THEN NULL ELSE p_role END);
 IF p_role='revoke' THEN
  DELETE FROM workspace.owner_transfers WHERE project_id=p_project AND to_account=p_member;
  UPDATE workspace.invitations i SET consumed_at=clock_timestamp()
  FROM identity.accounts a WHERE a.id=p_member AND i.project_id=p_project AND i.email=a.email AND i.consumed_at IS NULL;
 END IF;
END $$;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.pending_invites(bytea,uuid),workspace.cancel_invite(bytea,uuid,text),workspace.offer_transfer(bytea,uuid,uuid),workspace.cancel_transfer(bytea,uuid),workspace.transfer_status(bytea,uuid),workspace.accept_transfer(bytea,uuid),workspace.team_events(bytea,uuid) TO oly_workspace;'; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_identity') THEN EXECUTE 'GRANT SELECT ON identity.security_events TO oly_identity'; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_identity_retention') THEN
 EXECUTE 'GRANT USAGE ON SCHEMA workspace TO oly_identity_retention';
 EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.prune_team() TO oly_identity_retention';
 EXECUTE 'GRANT SELECT,DELETE ON identity.security_events TO oly_identity_retention';
 END IF;
END $$;
COMMIT;
