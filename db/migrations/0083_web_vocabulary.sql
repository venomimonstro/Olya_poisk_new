BEGIN;
CREATE FUNCTION corpus.web_vocabulary_titles() RETURNS TABLE(title text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $vocabulary$
 SELECT r.title::text
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND octet_length(r.title) BETWEEN 1 AND 8192
 ORDER BY d.id DESC LIMIT 5000
$vocabulary$;
ALTER FUNCTION corpus.web_vocabulary_titles() OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.web_vocabulary_titles() FROM PUBLIC;
DO $grants$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN GRANT EXECUTE ON FUNCTION corpus.web_vocabulary_titles() TO oly_search; END IF;
END
$grants$;
COMMIT;
