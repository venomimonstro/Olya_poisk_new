BEGIN;
CREATE FUNCTION workspace.coverage_report_v2(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(origin_registered boolean,approved boolean,known bigint,queued bigint,leased bigint,done bigint,failed bigint,documents bigint,published bigint,hidden bigint,last_checked timestamptz,paused bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT o.id IS NOT NULL,coalesce(o.allowed AND o.index_approved,false),
 j.total,j.pending,j.running,j.completed,j.errors,d.total,d.visible,d.hidden,d.checked,j.paused_count
 FROM (SELECT scope AS exact_origin) x
 LEFT JOIN crawl.origins o ON o.origin=x.exact_origin
 CROSS JOIN LATERAL (
 SELECT count(*) AS total,count(*) FILTER(WHERE state='queued') AS pending,
 count(*) FILTER(WHERE state='leased') AS running,count(*) FILTER(WHERE state='done') AS completed,
 count(*) FILTER(WHERE state='failed') AS errors,
 count(*) FILTER(WHERE state='paused') AS paused_count FROM crawl.jobs WHERE origin_id=o.id
 ) j
 CROSS JOIN LATERAL (
 SELECT count(*) AS total,
 count(*) FILTER(WHERE o.allowed AND o.index_approved AND doc.allowed AND NOT doc.crawl_hidden
 AND rev.id IS NOT NULL AND rev.policy_version=doc.policy_version AND rev.origin_policy_version=o.policy_version) AS visible,
 count(*) FILTER(WHERE NOT doc.allowed OR doc.crawl_hidden) AS hidden,max(doc.last_checked_at) AS checked
 FROM corpus.documents doc LEFT JOIN corpus.revisions rev ON rev.document_id=doc.id AND rev.id=doc.published_revision_id
 WHERE doc.origin_id=o.id
 ) d;
END $$;
REVOKE ALL ON FUNCTION workspace.coverage_report_v2(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.coverage_report_v2(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
-- Existing deployments receive narrow grants; fresh installs provision
-- runtime roles after migrations using the updated bootstrap files.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.coverage_report_v2(bytea,uuid,uuid) TO oly_workspace';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_worker') THEN
  EXECUTE 'GRANT UPDATE(etag_v1,etag_revision_id,etag_full_at) ON crawl.jobs TO oly_worker';
 END IF;
END $$;
COMMIT;
