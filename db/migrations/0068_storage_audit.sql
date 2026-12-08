BEGIN;
-- Read-only physical inventory and bounded CAS scrub through existing GC role.
-- The scrub never writes, repairs, or grants publication permission.
CREATE ROLE oly_storage_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus,crawl TO oly_storage_gate;
GRANT SELECT ON corpus.contents,corpus.documents,corpus.revisions,corpus.index_outbox,crawl.origins,crawl.jobs TO oly_storage_gate;

CREATE FUNCTION corpus.storage_relations() RETURNS TABLE(relation_name text,heap_bytes bigint,total_bytes bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT n.nspname||'.'||c.relname,pg_relation_size(c.oid),pg_total_relation_size(c.oid)
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname IN ('corpus','crawl') AND c.relkind IN ('r','m')
 ORDER BY n.nspname COLLATE "C",c.relname COLLATE "C"
$$;
REVOKE ALL ON FUNCTION corpus.storage_relations() FROM PUBLIC;
ALTER FUNCTION corpus.storage_relations() OWNER TO oly_storage_gate;
CREATE FUNCTION corpus.storage_counts() RETURNS TABLE(published bigint,documents bigint,revisions bigint,contents bigint,raw_bytes bigint,payload_bytes bigint,jobs bigint,outbox bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT
 (SELECT count(*) FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND r.indexed_at IS NOT NULL),
 (SELECT count(*) FROM corpus.documents),
 (SELECT count(*) FROM corpus.revisions),
 (SELECT count(*) FROM corpus.contents),
 (SELECT coalesce(sum(raw_size),0)::bigint FROM corpus.contents),
 (SELECT coalesce(sum(octet_length(payload)),0)::bigint FROM corpus.contents),
 (SELECT count(*) FROM crawl.jobs),
 (SELECT count(*) FROM corpus.index_outbox)
$$;
REVOKE ALL ON FUNCTION corpus.storage_counts() FROM PUBLIC;
ALTER FUNCTION corpus.storage_counts() OWNER TO oly_storage_gate;

CREATE FUNCTION corpus.scrub_contents(p_after bytea,p_limit integer)
RETURNS TABLE(digest bytea,raw_size integer,frame bytea,refs bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_after IS NULL OR octet_length(p_after) NOT IN (0,32) OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 50 THEN RAISE EXCEPTION 'invalid scrub page'; END IF;
 RETURN QUERY SELECT c.hash,c.raw_size,c.payload,(SELECT count(*) FROM corpus.revisions r WHERE r.content_hash=c.hash)
 FROM corpus.contents c WHERE c.hash>p_after ORDER BY c.hash LIMIT p_limit;
END $$;
REVOKE ALL ON FUNCTION corpus.scrub_contents(bytea,integer) FROM PUBLIC;
ALTER FUNCTION corpus.scrub_contents(bytea,integer) OWNER TO oly_storage_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_index_gc') THEN
 EXECUTE 'GRANT EXECUTE ON FUNCTION corpus.storage_relations(),corpus.storage_counts(),corpus.scrub_contents(bytea,integer) TO oly_index_gc';
 END IF;
END $$;
COMMIT;
