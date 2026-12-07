BEGIN;
GRANT SELECT(latest_revision_id) ON corpus.documents TO oly_workspace_gate;
GRANT SELECT(title,description,headings,cms,cms_confidence,schema_types,created_at,content_hash) ON corpus.revisions TO oly_workspace_gate;
GRANT SELECT(hash,raw_size) ON corpus.contents TO oly_workspace_gate;

CREATE FUNCTION workspace.audit_url(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS TABLE(title text,description text,heading_chars integer,body_bytes integer,cms text,cms_confidence integer,schema_types integer,revision_at timestamptz,published boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/'
 OR position('#' IN p_url)>0 THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY SELECT r.title,r.description,char_length(r.headings),c.raw_size,r.cms,r.cms_confidence::integer,r.schema_types::integer,r.created_at,
 coalesce(d.published_revision_id=r.id,false)
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 JOIN corpus.contents c ON c.hash=r.content_hash
 WHERE o.origin=scope AND o.allowed AND o.index_approved AND d.allowed AND NOT d.crawl_hidden
 AND d.url_hash=sha256(convert_to(p_url,'UTF8')) AND d.url=p_url
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version;
END $$;
REVOKE ALL ON FUNCTION workspace.audit_url(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.audit_url(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.audit_url(bytea,uuid,uuid,text) TO oly_workspace';
 END IF;
END $$;
COMMIT;
