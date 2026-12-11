BEGIN;
ALTER TABLE crawl.jobs DROP CONSTRAINT jobs_quality_reason_check;
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_quality_reason_check CHECK(quality_reason IN ('','parked_domain','soft_404','placeholder','restricted_offer','adult_media','unsafe_commercial','doorway_spam'));
-- Only the trusted crawl role can request evaluation of already persisted,
-- current-policy rejection evidence. No arbitrary domain or reason input.
CREATE FUNCTION crawl.quarantine_quality_origin(p_origin bigint,p_version bigint) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $q$
DECLARE site text; host text; evidence text; n bigint;
BEGIN
 PERFORM set_config('lock_timeout','2s',true);
 PERFORM pg_advisory_xact_lock(187823106,30);
 LOCK TABLE crawl.origins IN SHARE ROW EXCLUSIVE MODE;
 SELECT o.origin INTO site FROM crawl.origins o WHERE o.id=p_origin AND o.policy_version=p_version AND o.allowed AND o.index_approved;
 IF NOT FOUND THEN RETURN false; END IF;
 -- Homepage with explicit unsafe offer or adult media, OR at least three
 -- distinct rejected pages of the same class within seven days. Doorway
 -- spam never escalates from a single page. Parking requires historical
 -- substantive publication so ordinary empty domains are not permanent bans.
 SELECT j.quality_reason INTO evidence FROM crawl.jobs j
 WHERE j.origin_id=p_origin AND j.policy_version=p_version AND j.sitemap_depth=0
 AND j.quality_rejected_at>=statement_timestamp()-interval '7 days'
 AND j.quality_reason IN ('adult_media','restricted_offer','unsafe_commercial','doorway_spam','parked_domain')
 GROUP BY j.quality_reason
 HAVING (j.quality_reason IN ('adult_media','restricted_offer','unsafe_commercial') AND bool_or(j.url=site||'/'))
 OR (j.quality_reason IN ('adult_media','restricted_offer','unsafe_commercial','doorway_spam') AND count(*)>=3)
 OR (j.quality_reason='parked_domain' AND bool_or(j.url=site||'/') AND EXISTS(
  SELECT 1 FROM corpus.documents d JOIN corpus.revisions r ON r.document_id=d.id
  WHERE d.origin_id=p_origin AND r.indexed_at IS NOT NULL AND r.token_count>=100 AND r.origin_policy_version=p_version
  LIMIT 1))
 ORDER BY CASE j.quality_reason WHEN 'restricted_offer' THEN 1 WHEN 'adult_media' THEN 2 WHEN 'unsafe_commercial' THEN 3 WHEN 'doorway_spam' THEN 4 ELSE 5 END LIMIT 1;
 IF evidence IS NULL THEN RETURN false; END IF;
 host:=regexp_replace(split_part(split_part(site,'://',2),'/',1),'^www[.]','');
 n:=crawl.block_source_host(host,'Автоматический локальный карантин: '||evidence||'; подтверждённые наблюдения краулера; требуется проверка оператором.');
 RETURN n>0;
END
$q$;
REVOKE ALL ON FUNCTION crawl.quarantine_quality_origin(bigint,bigint) FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  GRANT EXECUTE ON FUNCTION crawl.quarantine_quality_origin(bigint,bigint) TO oly_crawl;
 END IF;
END $$;
COMMIT;
