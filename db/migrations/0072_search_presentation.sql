BEGIN;
CREATE ROLE oly_presentation_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus,crawl TO oly_presentation_gate;
GRANT SELECT(id,document_id,title,description,headings,heading_profile,snippet,policy_version,origin_policy_version,indexed_at) ON corpus.revisions TO oly_presentation_gate;
GRANT SELECT(id,origin_id,allowed,crawl_hidden,published_revision_id,policy_version) ON corpus.documents TO oly_presentation_gate;
GRANT SELECT(id,allowed,index_approved,policy_version) ON crawl.origins TO oly_presentation_gate;
CREATE FUNCTION corpus.search_presentation(p_ids bigint[])
RETURNS TABLE(document_id bigint,revision_id bigint,title text,description text,headings text,heading_profile text,snippet text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_ids IS NULL OR array_ndims(p_ids) IS DISTINCT FROM 1 OR cardinality(p_ids) NOT BETWEEN 1 AND 10 OR EXISTS(SELECT 1 FROM unnest(p_ids) x(id) WHERE x.id IS NULL OR x.id<=0) THEN RAISE EXCEPTION 'invalid presentation batch'; END IF;
 RETURN QUERY SELECT d.id,r.id,r.title::text,r.description::text,r.headings::text,r.heading_profile::text,r.snippet::text
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id AND d.published_revision_id=r.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE r.id=ANY(p_ids) AND r.indexed_at IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version;
END $$;
REVOKE ALL ON FUNCTION corpus.search_presentation(bigint[]) FROM PUBLIC;
ALTER FUNCTION corpus.search_presentation(bigint[]) OWNER TO oly_presentation_gate;
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION corpus.search_presentation(bigint[]) TO oly_search'; END IF; END $$;
COMMIT;
