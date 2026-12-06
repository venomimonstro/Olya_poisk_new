BEGIN;
ALTER TABLE workspace.property_challenges
 ADD COLUMN verify_attempts integer NOT NULL DEFAULT 0 CHECK(verify_attempts BETWEEN 0 AND 10),
 ADD COLUMN last_verify_at timestamptz;
GRANT UPDATE(verify_attempts,last_verify_at) ON workspace.property_challenges TO oly_workspace_gate;
-- Retire the unmetered load function; all clients must upgrade together.
DROP FUNCTION workspace.load_property_challenge(bytea,uuid);
CREATE FUNCTION workspace.load_property_challenge(p_session bytea,p_project uuid,p_id uuid)
RETURNS TABLE(project_id uuid,property_id uuid,origin text,method text,digest bytea,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 RETURN QUERY
 UPDATE workspace.property_challenges c
 SET verify_attempts=c.verify_attempts+1,last_verify_at=clock_timestamp()
 FROM workspace.properties p,workspace.memberships m
 WHERE c.id=p_id AND c.project_id=p_project AND c.account_id=actor
 AND p.id=c.property_id AND p.project_id=c.project_id AND p.revoked_at IS NULL
 AND m.project_id=c.project_id AND m.account_id=actor AND m.role='owner' AND m.revoked_at IS NULL
 AND c.consumed_at IS NULL AND c.expires_at>clock_timestamp() AND c.verify_attempts<10
 AND (c.last_verify_at IS NULL OR c.last_verify_at<=clock_timestamp()-interval '60 seconds')
 RETURNING c.project_id,c.property_id,p.origin,c.method,c.digest,c.expires_at;
END $$;
REVOKE ALL ON FUNCTION workspace.load_property_challenge(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.load_property_challenge(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
COMMIT;
