-- Origin policy changes invalidate all previous origin revision versions.
-- A clock-only version intentionally creates a gap requiring a fresh snapshot.
-- Do not combine this UPDATE with publication clock mutations in the same SQL statement.
BEGIN;
CREATE FUNCTION crawl.advance_origin_policy() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.policy_version < OLD.policy_version THEN
  RAISE EXCEPTION 'origin policy version cannot decrease';
 END IF;
 IF NEW.allowed IS DISTINCT FROM OLD.allowed AND NEW.policy_version=OLD.policy_version THEN
  NEW.policy_version := OLD.policy_version + 1;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER origin_policy_version BEFORE UPDATE OF allowed,policy_version ON crawl.origins
 FOR EACH ROW EXECUTE FUNCTION crawl.advance_origin_policy();
CREATE FUNCTION crawl.invalidate_origin_publication() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 UPDATE corpus.publication_clock SET version=version+1 WHERE singleton;
 IF NOT FOUND THEN RAISE EXCEPTION 'publication clock missing'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER origin_publication_barrier AFTER UPDATE OF allowed,policy_version ON crawl.origins
 FOR EACH ROW WHEN (OLD.allowed IS DISTINCT FROM NEW.allowed OR OLD.policy_version IS DISTINCT FROM NEW.policy_version)
 EXECUTE FUNCTION crawl.invalidate_origin_publication();
REVOKE ALL ON FUNCTION crawl.advance_origin_policy() FROM PUBLIC;
REVOKE ALL ON FUNCTION crawl.invalidate_origin_publication() FROM PUBLIC;
COMMIT;
