BEGIN;
CREATE ROLE oly_plan_admin NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial TO oly_plan_admin;
GRANT EXECUTE ON FUNCTION commercial.set_plan(uuid,text,boolean,timestamptz,integer,text) TO oly_plan_admin;
GRANT SELECT ON commercial.plan_audit TO oly_plan_admin;
-- Never grant this role to a customer-facing service.
GRANT EXECUTE ON FUNCTION commercial.set_offer(text,integer,integer,boolean) TO oly_plan_admin;
COMMIT;
