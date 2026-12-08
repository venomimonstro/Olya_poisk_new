BEGIN;
CREATE ROLE oly_billing NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial TO oly_billing;
GRANT SELECT ON commercial.orders TO oly_billing;
GRANT UPDATE(due_at) ON commercial.orders TO oly_billing;
GRANT EXECUTE ON FUNCTION commercial.record_payment(uuid,text,text,text,integer),commercial.wake_payment(text) TO oly_billing;
COMMIT;
