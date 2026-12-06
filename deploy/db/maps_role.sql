-- Apply only after optional PostGIS module.
BEGIN;
CREATE ROLE oly_maps_reader NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA geo TO oly_maps_reader;
GRANT SELECT ON geo.visible_places TO oly_maps_reader;
COMMIT;
