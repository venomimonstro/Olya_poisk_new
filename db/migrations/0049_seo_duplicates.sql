BEGIN;
CREATE INDEX documents_origin_id_audit ON corpus.documents(origin_id,id);
CREATE FUNCTION workspace.seo_duplicates(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS TABLE(url text,same_title boolean,same_description boolean,same_body boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/' OR position('#' IN p_url)>0 THEN
 RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY
 WITH target AS MATERIALIZED (
 SELECT d.id,d.origin_id,r.title,r.description,r.content_hash
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE o.origin=scope AND o.allowed AND o.index_approved AND d.allowed AND NOT d.crawl_hidden
 AND d.url_hash=sha256(convert_to(p_url,'UTF8')) AND d.url=p_url
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ), sample AS MATERIALIZED (
 SELECT d.id,d.url,d.allowed,d.crawl_hidden,d.policy_version,d.latest_revision_id,d.origin_id
 FROM target t JOIN corpus.documents d ON d.origin_id=t.origin_id
 ORDER BY d.id LIMIT 2000
 ), matches AS (
 SELECT d.url,(t.title<>'' AND r.title COLLATE "C"=t.title COLLATE "C") AS st,
 (t.description<>'' AND r.description COLLATE "C"=t.description COLLATE "C") AS sd,
 r.content_hash=t.content_hash AS sb,d.id
 FROM target t JOIN sample d ON d.origin_id=t.origin_id AND d.id<>t.id
 JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE d.allowed AND NOT d.crawl_hidden AND left(d.url,length(scope)+1)=scope||'/'
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 )
 SELECT m.url,m.st,m.sd,m.sb FROM matches m WHERE m.st OR m.sd OR m.sb ORDER BY m.id LIMIT 51;
END $$;
REVOKE ALL ON FUNCTION workspace.seo_duplicates(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.seo_duplicates(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
 EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.seo_duplicates(bytea,uuid,uuid,text) TO oly_workspace';
 END IF;
END $$;
COMMIT;
