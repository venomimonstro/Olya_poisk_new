BEGIN;
GRANT SELECT(created_at) ON corpus.revisions TO oly_presentation_gate;
-- First retained revision, not HTTP Last-Modified or current crawl time.
-- Existing context limits and current publication checks are preserved.
CREATE FUNCTION corpus.search_context_fresh(p_ids bigint[])
RETURNS TABLE(document_id bigint,revision_id bigint,title text,description text,headings text,heading_profile text,snippet text,category text,region text,first_observed timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fresh$
 SELECT b.document_id,b.revision_id,b.title,b.description,b.headings,b.heading_profile,b.snippet,b.category,b.region,
 f.created_at
 FROM corpus.search_context(p_ids) b CROSS JOIN LATERAL (
 SELECT r.created_at FROM corpus.revisions r WHERE r.document_id=b.document_id ORDER BY r.id LIMIT 1
 ) f
$fresh$;
ALTER FUNCTION corpus.search_context_fresh(bigint[]) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.search_context_fresh(bigint[]) FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN
 GRANT EXECUTE ON FUNCTION corpus.search_context_fresh(bigint[]) TO oly_search;
 END IF;
END $$;
COMMIT;
