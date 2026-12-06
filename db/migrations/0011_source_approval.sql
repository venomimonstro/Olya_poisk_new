BEGIN;
-- Admission to the crawl queue is not authorization to index content.
-- Existing origins default to denied until explicitly reviewed.
ALTER TABLE crawl.origins ADD COLUMN index_approved boolean NOT NULL DEFAULT false;
CREATE OR REPLACE FUNCTION crawl.advance_origin_policy() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.policy_version < OLD.policy_version THEN
  RAISE EXCEPTION 'origin policy version cannot decrease';
 END IF;
 IF (NEW.allowed IS DISTINCT FROM OLD.allowed OR NEW.index_approved IS DISTINCT FROM OLD.index_approved)
 AND NEW.policy_version=OLD.policy_version THEN
  NEW.policy_version := OLD.policy_version + 1;
 END IF;
 RETURN NEW;
END $$;
DROP TRIGGER origin_policy_version ON crawl.origins;
CREATE TRIGGER origin_policy_version BEFORE UPDATE OF allowed,index_approved,policy_version ON crawl.origins
 FOR EACH ROW EXECUTE FUNCTION crawl.advance_origin_policy();
DROP TRIGGER origin_publication_barrier ON crawl.origins;
CREATE TRIGGER origin_publication_barrier AFTER UPDATE OF allowed,index_approved,policy_version ON crawl.origins
 FOR EACH ROW WHEN (OLD.allowed IS DISTINCT FROM NEW.allowed OR OLD.index_approved IS DISTINCT FROM NEW.index_approved OR OLD.policy_version IS DISTINCT FROM NEW.policy_version)
 EXECUTE FUNCTION crawl.invalidate_origin_publication();
-- Deliberate gap forces all existing read registries to reload.
UPDATE corpus.publication_clock SET version=version+1 WHERE singleton;
COMMIT;
