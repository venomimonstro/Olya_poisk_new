BEGIN;
CREATE FUNCTION business.map_pause_provider(p_reason text) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $pause$
 UPDATE business.map_api_jobs SET state='paused',message=left(p_reason,300),updated_at=clock_timestamp() WHERE state='queued'
$pause$;
REVOKE ALL ON FUNCTION business.map_pause_provider(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION business.map_pause_provider(text) TO oly_source_admin;
CREATE OR REPLACE FUNCTION business.map_counts() RETURNS TABLE(region text,branches bigint,websites bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $counts$
 SELECT b.region,count(*),count(*) FILTER(WHERE o.host<>'') FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id JOIN business.sources s ON s.id=b.source_id
 WHERE b.active AND o.active AND s.approved AND s.approved_until>statement_timestamp() AND b.latitude IS NOT NULL GROUP BY b.region ORDER BY count(*) DESC LIMIT 2000
$counts$;
COMMIT;
