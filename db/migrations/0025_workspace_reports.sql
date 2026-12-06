BEGIN;
-- Only the NOLOGIN function owner reads these aggregate inputs.
GRANT USAGE ON SCHEMA crawl,corpus,analytics TO oly_workspace_gate;
GRANT SELECT(id,origin,allowed,index_approved,policy_version) ON crawl.origins TO oly_workspace_gate;
GRANT SELECT(origin_id,state) ON crawl.jobs TO oly_workspace_gate;
GRANT SELECT(id,origin_id,allowed,crawl_hidden,policy_version,published_revision_id,last_checked_at) ON corpus.documents TO oly_workspace_gate;
GRANT SELECT(id,document_id,policy_version,origin_policy_version) ON corpus.revisions TO oly_workspace_gate;
GRANT SELECT(id,property_id,project_id,active) ON analytics.counters TO oly_workspace_gate;
GRANT SELECT(counter_id,day,kind,key,events) ON analytics.daily TO oly_workspace_gate;
CREATE INDEX IF NOT EXISTS jobs_origin_state_report ON crawl.jobs(origin_id,state);
CREATE INDEX IF NOT EXISTS counters_property_report ON analytics.counters(property_id,project_id,id);
CREATE FUNCTION workspace.report_scope(p_session bytea,p_project uuid,p_property uuid) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; scope text;
BEGIN
 actor:=workspace.session_actor(p_session);
 PERFORM 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor
 AND m.role IN ('owner','seo','analyst') AND m.revoked_at IS NULL FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 SELECT p.origin INTO scope FROM workspace.properties p
 WHERE p.id=p_property AND p.project_id=p_project AND p.revoked_at IS NULL
 AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp() FOR SHARE;
 IF scope IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN scope;
END $$;
REVOKE ALL ON FUNCTION workspace.report_scope(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.report_scope(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.coverage_report(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(origin_registered boolean,approved boolean,known bigint,queued bigint,leased bigint,done bigint,failed bigint,documents bigint,published bigint,hidden bigint,last_checked timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT o.id IS NOT NULL,coalesce(o.allowed AND o.index_approved,false),
 j.total,j.pending,j.running,j.completed,j.errors,d.total,d.visible,d.hidden,d.checked
 FROM (SELECT scope AS exact_origin) x
 LEFT JOIN crawl.origins o ON o.origin=x.exact_origin
 CROSS JOIN LATERAL (
 SELECT count(*) AS total,count(*) FILTER(WHERE state='queued') AS pending,
 count(*) FILTER(WHERE state='leased') AS running,count(*) FILTER(WHERE state='done') AS completed,
 count(*) FILTER(WHERE state='failed') AS errors FROM crawl.jobs WHERE origin_id=o.id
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
REVOKE ALL ON FUNCTION workspace.coverage_report(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.coverage_report(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.metrics_report(p_session bytea,p_project uuid,p_property uuid,p_days integer)
RETURNS TABLE(day date,pageviews bigint,goals bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE today date;
BEGIN
 PERFORM workspace.report_scope(p_session,p_project,p_property);
 IF p_days IS NULL OR p_days NOT IN (7,30,90) THEN RAISE EXCEPTION 'invalid report period'; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 RETURN QUERY
 WITH totals AS (
 SELECT a.day,sum(a.events) FILTER(WHERE a.kind='pageview')::bigint AS views,
 sum(a.events) FILTER(WHERE a.kind='goal')::bigint AS goal_count
 FROM analytics.daily a JOIN analytics.counters c ON c.id=a.counter_id
 WHERE c.property_id=p_property AND c.project_id=p_project AND a.day BETWEEN today-p_days+1 AND today
 GROUP BY a.day
 )
 SELECT today-g.n,coalesce(t.views,0::bigint),coalesce(t.goal_count,0::bigint)
 FROM generate_series(0,p_days-1) g(n) LEFT JOIN totals t ON t.day=today-g.n
 ORDER BY 1;
END $$;
REVOKE ALL ON FUNCTION workspace.metrics_report(bytea,uuid,uuid,integer) FROM PUBLIC;
ALTER FUNCTION workspace.metrics_report(bytea,uuid,uuid,integer) OWNER TO oly_workspace_gate;
COMMIT;
