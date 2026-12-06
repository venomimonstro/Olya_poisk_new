-- Execute as trusted migration provisioner with role creation privileges.
-- This NOLOGIN role owns only a narrow verifier, never granted to collector.
BEGIN;
CREATE ROLE oly_metrics_verifier NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA workspace,analytics TO oly_metrics_verifier;
GRANT SELECT(id,project_id,origin,verified_at,verification_expires_at,revoked_at) ON workspace.properties TO oly_metrics_verifier;
-- Row-lock privilege; the RLS WITH CHECK rejects any resulting updated row.
GRANT UPDATE(verified_at) ON workspace.properties TO oly_metrics_verifier;
CREATE POLICY metrics_verifier_read ON workspace.properties FOR SELECT TO oly_metrics_verifier USING (true);
CREATE POLICY metrics_verifier_lock ON workspace.properties FOR UPDATE TO oly_metrics_verifier USING (true) WITH CHECK (false);
CREATE FUNCTION analytics.property_eligible(p_id uuid,p_project uuid,p_origin text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE eligible boolean;
BEGIN
 SELECT origin=p_origin AND revoked_at IS NULL AND verified_at IS NOT NULL AND verification_expires_at>clock_timestamp()
 INTO eligible FROM workspace.properties WHERE id=p_id AND project_id=p_project FOR SHARE;
 RETURN coalesce(eligible,false);
END $$;
REVOKE ALL ON FUNCTION analytics.property_eligible(uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION analytics.property_eligible(uuid,uuid,text) OWNER TO oly_metrics_verifier;
COMMIT;
