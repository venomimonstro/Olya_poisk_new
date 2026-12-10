BEGIN;
GRANT SELECT(content_hash,cms,cms_confidence,page_kind,profile_version,quality_flags,token_count,script_group) ON corpus.revisions TO oly_presentation_gate;
-- Bounded observations from current published revisions only. No global
-- corpus scan, automatic blocking, or change to publication eligibility.
CREATE FUNCTION crawl.site_passport(p_origin bigint)
RETURNS TABLE(sample_count bigint,profiled_count bigint,unique_content bigint,quality_warnings bigint,product_count bigint,article_count bigint,service_count bigint,unknown_count bigint,cms text,script_group text,avg_tokens bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $passport$
 WITH sample AS MATERIALIZED(
 SELECT r.content_hash,r.cms,r.cms_confidence,r.page_kind,r.profile_version,r.quality_flags,r.token_count,r.script_group
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 WHERE o.id=p_origin AND o.allowed AND o.index_approved AND d.allowed AND NOT d.crawl_hidden
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY (d.url=o.origin||'/') DESC,d.id LIMIT 50
 ), cms_counts AS (
 SELECT s.cms,count(*) AS n FROM sample s WHERE s.cms_confidence>=50 AND s.cms NOT IN ('','unknown') GROUP BY s.cms
 ), script_counts AS (
 SELECT s.script_group,count(*) AS n FROM sample s WHERE s.profile_version=1 AND s.script_group<>'unknown' GROUP BY s.script_group
 )
 SELECT count(*),count(*) FILTER(WHERE s.profile_version=1),count(DISTINCT s.content_hash),
 count(*) FILTER(WHERE s.profile_version=1 AND s.quality_flags<>0),
 count(*) FILTER(WHERE s.page_kind='product'),count(*) FILTER(WHERE s.page_kind='article'),
 count(*) FILTER(WHERE s.page_kind IN ('service','local_business')),count(*) FILTER(WHERE s.page_kind='unknown'),
 coalesce((SELECT CASE WHEN count(*)=1 THEN min(c.cms) END FROM cms_counts c WHERE c.n=(SELECT max(n) FROM cms_counts)),'unknown'),
 coalesce((SELECT CASE WHEN count(*)=1 THEN min(c.script_group) END FROM script_counts c WHERE c.n=(SELECT max(n) FROM script_counts)),'unknown'),
 coalesce(round(avg(s.token_count) FILTER(WHERE s.profile_version=1)),0)::bigint FROM sample s
$passport$;
ALTER FUNCTION crawl.site_passport(bigint) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION crawl.site_passport(bigint) FROM PUBLIC;
DO $grant$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
  GRANT EXECUTE ON FUNCTION crawl.site_passport(bigint) TO oly_source_admin;
 END IF;
END
$grant$;
COMMIT;
