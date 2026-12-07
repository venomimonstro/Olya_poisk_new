BEGIN;
CREATE FUNCTION workspace.site_seo_summary(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(scanned integer,truncated boolean,eligible integer,missing_title integer,missing_description integer,missing_headings integer,title_groups integer,description_groups integer,body_groups integer,title_duplicates integer,description_duplicates integer,body_duplicates integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY WITH candidates AS MATERIALIZED (
 SELECT d.id,d.url,d.allowed,d.crawl_hidden,d.policy_version,d.latest_revision_id,o.policy_version AS origin_version
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 WHERE o.origin=scope AND o.allowed AND o.index_approved
 ORDER BY d.id LIMIT 2001
 ), sample AS MATERIALIZED (
 SELECT * FROM candidates ORDER BY id LIMIT 2000
 ), current_revisions AS MATERIALIZED (
 SELECT r.title,r.description,r.headings,r.content_hash
 FROM sample d JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE d.allowed AND NOT d.crawl_hidden AND left(d.url,length(scope)+1)=scope||'/'
 AND r.policy_version=d.policy_version AND r.origin_policy_version=d.origin_version
 ), tg AS (SELECT count(*)::integer AS n FROM current_revisions WHERE title<>'' GROUP BY title COLLATE "C" HAVING count(*)>1),
 dg AS (SELECT count(*)::integer AS n FROM current_revisions WHERE description<>'' GROUP BY description COLLATE "C" HAVING count(*)>1),
 bg AS (SELECT count(*)::integer AS n FROM current_revisions GROUP BY content_hash HAVING count(*)>1)
 SELECT (SELECT count(*)::integer FROM sample),(SELECT count(*)>2000 FROM candidates),
 count(*)::integer,count(*) FILTER(WHERE r.title='')::integer,
 count(*) FILTER(WHERE r.description='')::integer,count(*) FILTER(WHERE r.headings='')::integer,
 (SELECT count(*)::integer FROM tg),(SELECT count(*)::integer FROM dg),(SELECT count(*)::integer FROM bg),
 (SELECT coalesce(sum(n),0)::integer FROM tg),(SELECT coalesce(sum(n),0)::integer FROM dg),(SELECT coalesce(sum(n),0)::integer FROM bg)
 FROM current_revisions r;
END $$;
REVOKE ALL ON FUNCTION workspace.site_seo_summary(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.site_seo_summary(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
 EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.site_seo_summary(bytea,uuid,uuid) TO oly_workspace';
 END IF;
END $$;
COMMIT;
