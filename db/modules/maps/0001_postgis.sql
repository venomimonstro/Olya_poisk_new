-- Optional Maps module. Install supported PostGIS package first.
-- Deliberately fail if PostGIS is already installed in another schema;
-- operator must reconcile extension placement rather than silently reuse it.
BEGIN;
CREATE SCHEMA geo;
REVOKE ALL ON SCHEMA geo FROM PUBLIC;
CREATE EXTENSION postgis WITH SCHEMA geo;
ALTER TABLE business.branches ADD COLUMN location geo.geography(Point,4326)
 GENERATED ALWAYS AS (
 CASE WHEN latitude IS NULL THEN NULL
 ELSE geo.ST_SetSRID(geo.ST_MakePoint(longitude,latitude),4326)::geo.geography END
 ) STORED;
CREATE INDEX business_branch_location ON business.branches USING gist(location)
 WHERE active AND location IS NOT NULL;
CREATE VIEW geo.visible_places WITH(security_barrier=true) AS
 SELECT b.id,o.id AS organization_id,o.name,o.website,o.category,o.cms,o.host,
 b.region,b.address,src.label AS source,least(b.observed_at,o.observed_at) AS observed_at,
 b.latitude,b.longitude,b.location,o.search_vector
 FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id AND o.source_id=b.source_id
 JOIN business.sources src ON src.id=b.source_id
 WHERE src.approved AND src.approved_until>clock_timestamp() AND o.active AND b.active AND b.location IS NOT NULL;
REVOKE ALL ON geo.visible_places FROM PUBLIC;
COMMIT;
