BEGIN;
ALTER TABLE corpus.revisions ADD COLUMN canonical_hash text NOT NULL DEFAULT ''
 CHECK(canonical_hash='' OR canonical_hash ~ '^[0-9a-f]{64}$');
GRANT SELECT(canonical_hash,simhash,page_kind,title,description,headings,heading_profile,snippet) ON corpus.revisions TO oly_quality_gate;
GRANT SELECT(url_hash) ON corpus.documents TO oly_quality_gate;
CREATE FUNCTION corpus.search_duplicate_signals(p_ids bigint[])
RETURNS TABLE(document_id bigint,revision_id bigint,origin_id bigint,body_hash text,metadata_hash text,url_hash text,canonical_hash text,simhash bigint,token_count integer,page_kind text,schema_types integer)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $duplicates$
BEGIN
 IF p_ids IS NULL OR array_ndims(p_ids) IS DISTINCT FROM 1 OR cardinality(p_ids) NOT BETWEEN 1 AND 100
 OR EXISTS(SELECT 1 FROM unnest(p_ids) x(id) WHERE x.id IS NULL OR x.id<=0)
 THEN RAISE EXCEPTION 'invalid duplicate batch'; END IF;
 RETURN QUERY
 SELECT d.id,r.id,d.origin_id,encode(r.content_hash,'hex'),
 encode(sha256(convert_to(jsonb_build_array(r.title,r.description,r.headings,r.heading_profile,r.snippet,r.schema_types,r.product_key)::text,'UTF8')),'hex'),
 encode(d.url_hash,'hex'),r.canonical_hash,r.simhash,r.token_count,r.page_kind,r.schema_types::integer
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id AND d.published_revision_id=r.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE r.id=ANY(p_ids) AND r.profile_version=1 AND r.indexed_at IS NOT NULL AND d.allowed AND NOT d.crawl_hidden
 AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version;
END
$duplicates$;
ALTER FUNCTION corpus.search_duplicate_signals(bigint[]) OWNER TO oly_quality_gate;
REVOKE ALL ON FUNCTION corpus.search_duplicate_signals(bigint[]) FROM PUBLIC;
DO $grant$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN
  GRANT EXECUTE ON FUNCTION corpus.search_duplicate_signals(bigint[]) TO oly_search;
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  GRANT INSERT(canonical_hash) ON corpus.revisions TO oly_crawl;
 END IF;
END
$grant$;
COMMIT;
