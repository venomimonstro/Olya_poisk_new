BEGIN;
CREATE VIEW business.visible_branches WITH(security_barrier=true) AS
 SELECT b.id,o.id AS organization_id,o.name,o.website,o.category,o.cms,o.host,
 b.region,b.address,src.label AS source,least(b.observed_at,o.observed_at) AS observed_at,
 b.latitude,b.longitude,o.search_vector
 FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id AND o.source_id=b.source_id
 JOIN business.sources src ON src.id=b.source_id
 WHERE src.approved AND src.approved_until>clock_timestamp() AND o.active AND b.active;
REVOKE ALL ON business.visible_branches FROM PUBLIC;
COMMIT;
