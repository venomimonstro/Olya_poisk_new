BEGIN;
-- Keep the tenant subquery policy away from the narrow NOLOGIN verifier.
-- Runtime tenant authentication must still bind the transaction context;
-- the group is deliberately not a LOGIN role.
CREATE ROLE oly_tenant_reader NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA workspace TO oly_tenant_reader;
GRANT SELECT ON workspace.properties,workspace.projects,workspace.memberships TO oly_tenant_reader;
ALTER POLICY property_read_member ON workspace.properties TO oly_tenant_reader;
COMMIT;
