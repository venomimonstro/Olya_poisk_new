-- Base Business Search read role. No raw registry/source access.
BEGIN;
CREATE ROLE oly_business_reader NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA business TO oly_business_reader;
GRANT SELECT ON business.visible_branches TO oly_business_reader;
COMMIT;
