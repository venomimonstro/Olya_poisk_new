BEGIN;
ALTER TABLE corpus.revisions ADD COLUMN schema_types smallint NOT NULL DEFAULT 0 CHECK(schema_types BETWEEN 0 AND 31),
 ADD COLUMN product_key text NOT NULL DEFAULT '';
ALTER TABLE corpus.revisions ADD CONSTRAINT revisions_product_key CHECK(
 product_key='' OR ((schema_types & 1)=1 AND product_key ~ '^product:[a-f0-9]{64}$'));
-- The HTML extraction profile changed; old validators must not bypass it.
-- Stop crawl/worker processes before applying this migration.
UPDATE crawl.jobs SET etag_v1='',etag_revision_id=NULL,etag_full_at=NULL WHERE etag_v1<>'';
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT INSERT(schema_types,product_key) ON corpus.revisions TO oly_crawl';
 END IF;
END $$;
COMMIT;
