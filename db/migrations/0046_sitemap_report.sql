BEGIN;
GRANT SELECT(sitemap_entries,sitemap_partial,sitemap_checked_at) ON crawl.jobs TO oly_workspace_gate;

CREATE FUNCTION workspace.list_sitemaps(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(url text,queue_state text,depth integer,attempts integer,entries integer,partial boolean,checked_at timestamptz,due_at timestamptz,submitted_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT j.url,j.state,j.sitemap_depth::integer,j.attempts,j.sitemap_entries,j.sitemap_partial,
 j.sitemap_checked_at,j.due_at,j.webmaster_submitted_at
 FROM crawl.origins o JOIN crawl.jobs j ON j.origin_id=o.id
 WHERE o.origin=scope AND j.sitemap_depth>0 AND left(j.url,length(scope)+1)=scope||'/'
 ORDER BY j.id LIMIT 17;
END $$;
REVOKE ALL ON FUNCTION workspace.list_sitemaps(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.list_sitemaps(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.list_sitemaps(bytea,uuid,uuid) TO oly_workspace';
 END IF;
END $$;
COMMIT;
