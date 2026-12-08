BEGIN;
-- Separate trusted offline collector. No direct DELETE grant to operator.
CREATE ROLE oly_gc_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus,crawl TO oly_gc_gate;
GRANT SELECT ON corpus.revisions,corpus.documents,corpus.contents,corpus.index_outbox,corpus.link_observations TO oly_gc_gate;
GRANT SELECT(id,etag_revision_id) ON crawl.jobs TO oly_gc_gate;
GRANT SELECT(id) ON crawl.origins TO oly_gc_gate;
GRANT UPDATE(published_revision_id) ON corpus.documents TO oly_gc_gate;
GRANT UPDATE(http_next_at) ON crawl.origins TO oly_gc_gate;
GRANT DELETE ON corpus.revisions,corpus.contents TO oly_gc_gate;
CREATE INDEX jobs_etag_revision_gc ON crawl.jobs(etag_revision_id) WHERE etag_revision_id IS NOT NULL;
CREATE INDEX link_observation_revision_gc ON corpus.link_observations(revision_id);
CREATE TABLE corpus.gc_audit(
 revision_id bigint PRIMARY KEY,
 content_hash bytea NOT NULL CHECK(octet_length(content_hash)=32),
 content_removed boolean NOT NULL,
 reclaimed_payload_bytes integer NOT NULL CHECK(reclaimed_payload_bytes BETWEEN 0 AND 135168),
 actor text NOT NULL,
 collected_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON corpus.gc_audit FROM PUBLIC;
GRANT INSERT ON corpus.gc_audit TO oly_gc_gate;
CREATE VIEW corpus.gc_eligible WITH(security_barrier=true) AS
 SELECT r.id AS revision_id,r.document_id,d.origin_id,r.content_hash
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id
 WHERE r.created_at<clock_timestamp()-interval '30 days'
 AND d.latest_revision_id>r.id AND d.published_revision_id IS DISTINCT FROM r.id
 AND NOT EXISTS(SELECT 1 FROM corpus.index_outbox q WHERE q.revision_id=r.id)
 AND NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.etag_revision_id=r.id)
 AND NOT EXISTS(SELECT 1 FROM corpus.link_observations l WHERE l.revision_id=r.id);
REVOKE ALL ON corpus.gc_eligible FROM PUBLIC;
GRANT SELECT ON corpus.gc_eligible TO oly_gc_gate;
CREATE FUNCTION corpus.gc_candidates(p_after bigint,p_limit integer) RETURNS TABLE(revision_id bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_after IS NULL OR p_after<0 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 50 THEN RAISE EXCEPTION 'invalid GC page'; END IF;
 RETURN QUERY SELECT v.revision_id FROM corpus.gc_eligible v WHERE v.revision_id>p_after ORDER BY v.revision_id LIMIT p_limit;
END $$;
REVOKE ALL ON FUNCTION corpus.gc_candidates(bigint,integer) FROM PUBLIC;
ALTER FUNCTION corpus.gc_candidates(bigint,integer) OWNER TO oly_gc_gate;
CREATE FUNCTION corpus.gc_revision(p_id bigint) RETURNS TABLE(revision_removed boolean,content_removed boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE doc bigint;site bigint;h bytea;bytes integer;did boolean:=false;
BEGIN
 IF p_id IS NULL OR p_id<1 OR current_setting('transaction_isolation')<>'read committed' THEN RAISE EXCEPTION 'invalid GC request'; END IF;
 -- Caller has proven exact engine absence in the maintenance window.
 SELECT v.document_id,v.origin_id INTO doc,site FROM corpus.gc_eligible v WHERE v.revision_id=p_id;
 IF NOT FOUND THEN RETURN QUERY SELECT false,false;RETURN; END IF;
 PERFORM 1 FROM crawl.origins WHERE id=site FOR UPDATE;
 PERFORM 1 FROM corpus.documents WHERE id=doc AND origin_id=site FOR UPDATE;
 SELECT v.content_hash INTO h FROM corpus.gc_eligible v WHERE v.revision_id=p_id;
 IF NOT FOUND THEN RETURN QUERY SELECT false,false;RETURN; END IF;
 DELETE FROM corpus.revisions WHERE id=p_id AND document_id=doc;
 IF NOT FOUND THEN RETURN QUERY SELECT false,false;RETURN; END IF;
 -- FK protects shared content under unexpected concurrent insertion.
 DELETE FROM corpus.contents c WHERE c.hash=h AND NOT EXISTS(SELECT 1 FROM corpus.revisions r WHERE r.content_hash=h)
 RETURNING octet_length(c.payload) INTO bytes;
 did:=FOUND;
 INSERT INTO corpus.gc_audit(revision_id,content_hash,content_removed,reclaimed_payload_bytes,actor) VALUES(p_id,h,did,coalesce(bytes,0),session_user);
 RETURN QUERY SELECT true,did;
END $$;
REVOKE ALL ON FUNCTION corpus.gc_revision(bigint) FROM PUBLIC;
ALTER FUNCTION corpus.gc_revision(bigint) OWNER TO oly_gc_gate;
COMMIT;
