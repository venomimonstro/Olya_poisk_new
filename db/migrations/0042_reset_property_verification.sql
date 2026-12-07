BEGIN;
CREATE INDEX property_challenges_pending_property ON workspace.property_challenges(property_id,project_id) WHERE consumed_at IS NULL;

-- Suspend ownership rights, not the public crawler or search publication.
-- Same project -> membership -> property -> challenge lock order as issue
-- and confirm. In-flight network proof cannot resurrect a consumed token.
CREATE FUNCTION workspace.reset_property_verification(p_session bytea,p_project uuid,p_property uuid)
RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE reset_at timestamptz;
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 PERFORM 1 FROM workspace.properties p
 WHERE p.id=p_property AND p.project_id=p_project AND p.revoked_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 reset_at:=clock_timestamp();
 UPDATE workspace.properties p
 SET verified_at=NULL,verification_expires_at=NULL
 WHERE p.id=p_property AND p.project_id=p_project;
 UPDATE workspace.property_challenges c SET consumed_at=reset_at
 WHERE c.property_id=p_property AND c.project_id=p_project AND c.consumed_at IS NULL;
END $$;
REVOKE ALL ON FUNCTION workspace.reset_property_verification(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.reset_property_verification(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.reset_property_verification(bytea,uuid,uuid) TO oly_workspace';
 END IF;
END $$;
COMMIT;
