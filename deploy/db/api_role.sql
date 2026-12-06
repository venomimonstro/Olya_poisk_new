BEGIN;
CREATE ROLE oly_api NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial TO oly_api;
GRANT EXECUTE ON FUNCTION commercial.authorize(text,bytea,text,boolean) TO oly_api;
-- No direct SELECT of digests, entitlement or property tables.
COMMIT;
