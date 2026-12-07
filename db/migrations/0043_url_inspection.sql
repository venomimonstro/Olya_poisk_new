BEGIN;
-- Only the existing NOLOGIN gate receives additional narrow read rights.
GRANT SELECT(id,url,url_hash,attempts,due_at,sitemap_depth) ON crawl.jobs TO oly_workspace_gate;
GRANT SELECT(url,url_hash) ON corpus.documents TO oly_workspace_gate;

CREATE FUNCTION workspace.inspect_url(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS TABLE(status text,queue_state text,attempts integer,last_checked timestamptz,due_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text; url_digest bytea;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/'
 OR position('#' IN p_url)>0 THEN
  RAISE EXCEPTION 'access denied' USING ERRCODE='42501';
 END IF;
 url_digest:=sha256(convert_to(p_url,'UTF8'));
 -- Exact origin and hash AND full URL comparison. No wildcard or live fetch.
 -- Publication state is the same durable policy predicate as coverage v2.
 RETURN QUERY SELECT
 CASE
  WHEN o.id IS NULL THEN 'not_registered'
  WHEN NOT(o.allowed AND o.index_approved) THEN 'origin_blocked'
  WHEN d.id IS NULL AND j.id IS NULL THEN 'unknown'
  WHEN d.id IS NULL THEN 'discovered'
  WHEN NOT d.allowed THEN 'admin_blocked'
  WHEN d.crawl_hidden THEN 'hidden'
  WHEN r.id IS NOT NULL AND r.policy_version=d.policy_version
   AND r.origin_policy_version=o.policy_version THEN 'published'
  ELSE 'not_published'
 END::text,
 coalesce(j.state,'unknown'),coalesce(j.attempts,0),d.last_checked_at,j.due_at
 FROM (SELECT scope AS exact_origin) x
 LEFT JOIN crawl.origins o ON o.origin=x.exact_origin
 LEFT JOIN crawl.jobs j ON j.origin_id=o.id AND j.url_hash=url_digest AND j.url=p_url AND j.sitemap_depth=0
 LEFT JOIN corpus.documents d ON d.origin_id=o.id AND d.url_hash=url_digest AND d.url=p_url
 LEFT JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.published_revision_id;
END $$;
REVOKE ALL ON FUNCTION workspace.inspect_url(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.inspect_url(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.inspect_url(bytea,uuid,uuid,text) TO oly_workspace';
 END IF;
END $$;
COMMIT;
