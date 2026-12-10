BEGIN;
ALTER TABLE crawl.jobs ADD COLUMN quality_reason text NOT NULL DEFAULT ''
 CHECK(quality_reason IN ('','parked_domain','soft_404','placeholder')),
 ADD COLUMN quality_rejected_at timestamptz;
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_quality_observation_valid
 CHECK((quality_reason='' AND quality_rejected_at IS NULL) OR (quality_reason<>'' AND quality_rejected_at IS NOT NULL AND sitemap_depth=0));
-- Sparse diagnostic index; rejected observations are not documents.
CREATE INDEX jobs_quality_rejected_idx ON crawl.jobs(quality_reason,quality_rejected_at DESC) WHERE quality_reason<>'';
DO $grant$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  GRANT UPDATE(quality_reason,quality_rejected_at) ON crawl.jobs TO oly_crawl;
 END IF;
END
$grant$;
COMMIT;
