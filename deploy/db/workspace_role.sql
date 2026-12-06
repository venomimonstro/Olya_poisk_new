BEGIN;
CREATE ROLE oly_workspace NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA workspace TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.list_projects(bytea),workspace.create_project(bytea,uuid,text),
 workspace.list_properties(bytea,uuid),workspace.issue_property_challenge(bytea,uuid,uuid,uuid,text,text,bytea),
 workspace.load_property_challenge(bytea,uuid,uuid),workspace.confirm_property_challenge(bytea,uuid,bytea) TO oly_workspace;
-- NO direct table grants, no membership of oly_workspace_gate.
GRANT EXECUTE ON FUNCTION workspace.coverage_report(bytea,uuid,uuid),workspace.metrics_report(bytea,uuid,uuid,integer) TO oly_workspace;
COMMIT;
