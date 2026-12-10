BEGIN;
CREATE FUNCTION crawl.source_quality_rejections(p_origin bigint)
RETURNS TABLE(url text,reason text,observed_at timestamptz,next_check timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $quality$
 SELECT split_part(j.url,'?',1),j.quality_reason,j.quality_rejected_at,j.due_at
 FROM crawl.jobs j WHERE j.origin_id=p_origin AND j.quality_reason<>''
 ORDER BY j.quality_rejected_at DESC,j.id DESC LIMIT 50
$quality$;
ALTER FUNCTION crawl.source_quality_rejections(bigint) OWNER TO oly_source_gate;
REVOKE ALL ON FUNCTION crawl.source_quality_rejections(bigint) FROM PUBLIC;
DO $grant$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
  GRANT EXECUTE ON FUNCTION crawl.source_quality_rejections(bigint) TO oly_source_admin;
 END IF;
END
$grant$;
COMMIT;
