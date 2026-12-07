BEGIN;
ALTER TABLE corpus.revisions ADD COLUMN headings text NOT NULL DEFAULT '' CHECK(octet_length(headings)<=8192),
 ADD COLUMN cms text NOT NULL DEFAULT '',
 ADD COLUMN cms_confidence smallint NOT NULL DEFAULT 0;
ALTER TABLE corpus.revisions ADD CONSTRAINT revisions_cms_evidence CHECK(
 (cms='' AND cms_confidence=0) OR (cms IN ('wordpress','bitrix','drupal','joomla','tilda','shopify') AND cms_confidence IN (1,2)));
-- Extraction changed. Invalidate v1 HTTP validators before deploying the
-- new binaries (stop crawl and worker services during maintenance).
UPDATE crawl.jobs SET etag_v1='',etag_revision_id=NULL,etag_full_at=NULL WHERE etag_v1<>'';
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT INSERT(headings,cms,cms_confidence) ON corpus.revisions TO oly_crawl';
 END IF;
END $$;
COMMIT;
