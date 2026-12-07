BEGIN;
-- Only move an existing completed HTML job's due time. Never grant a
-- lease, increase priority, insert a job, reset attempts or publish a page.
ALTER TABLE crawl.jobs ADD COLUMN webmaster_requested_at timestamptz;
CREATE INDEX jobs_webmaster_recent ON crawl.jobs(origin_id,webmaster_requested_at)
 WHERE webmaster_requested_at IS NOT NULL;
CREATE TABLE workspace.recrawl_budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_day date NOT NULL DEFAULT ((clock_timestamp() AT TIME ZONE 'UTC')::date),
 used integer NOT NULL DEFAULT 0 CHECK(used BETWEEN 0 AND 100)
);
INSERT INTO workspace.recrawl_budget DEFAULT VALUES;
REVOKE ALL ON workspace.recrawl_budget FROM PUBLIC;
GRANT SELECT,UPDATE(budget_day,used) ON workspace.recrawl_budget TO oly_workspace_gate;
GRANT SELECT(webmaster_requested_at),UPDATE(due_at,webmaster_requested_at) ON crawl.jobs TO oly_workspace_gate;

CREATE FUNCTION workspace.request_recrawl(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text; url_digest bytea; job_id bigint; source_id bigint;
 old_due timestamptz; prior_request timestamptz; requested_at timestamptz;
 today date; saved_day date; used_count integer;
BEGIN
 -- Owner-only; keeps project, membership and property locks until commit.
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/'
 OR position('#' IN p_url)>0 THEN
  RAISE EXCEPTION 'access denied' USING ERRCODE='42501';
 END IF;
 url_digest:=sha256(convert_to(p_url,'UTF8'));
 -- The normal scheduler and ingestion already serialize against this job.
 -- Do not acquire origin/capacity locks after locking the job. The scheduler
 -- independently fences origin policy and document permission before fetch.
 SELECT j.id,j.origin_id,j.due_at,j.webmaster_requested_at
 INTO job_id,source_id,old_due,prior_request
 FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
 WHERE o.origin=scope AND o.allowed AND o.index_approved
 AND j.url_hash=url_digest AND j.url=p_url AND j.sitemap_depth=0 AND j.state='done'
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id
 AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url))
 FOR UPDATE OF j;
 IF NOT FOUND THEN RETURN 'not_eligible'; END IF;
 IF old_due<=clock_timestamp() THEN RETURN 'already_due'; END IF;
 -- Serialize every accepted request, even across projects for the same host.
 -- Read subsequent rolling-window counts at READ COMMITTED; competing
 -- writes under stricter isolation must serialize or abort on the budget row.
 SELECT b.budget_day,b.used INTO saved_day,used_count
 FROM workspace.recrawl_budget b WHERE b.singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'recrawl budget unavailable'; END IF;
 requested_at:=clock_timestamp();
 today:=(requested_at AT TIME ZONE 'UTC')::date;
 IF today<saved_day THEN RAISE EXCEPTION 'recrawl clock rollback'; END IF;
 IF today>saved_day THEN used_count:=0; END IF;
 IF old_due<=requested_at THEN RETURN 'already_due'; END IF;
 IF prior_request IS NOT NULL AND prior_request>requested_at-interval '24 hours' THEN RETURN 'cooldown'; END IF;
 IF used_count>=100 OR (SELECT count(*) FROM crawl.jobs j
 WHERE j.origin_id=source_id AND j.webmaster_requested_at>requested_at-interval '24 hours')>=5
 THEN RETURN 'quota'; END IF;
 -- Verify the still-locked property has not expired during contention.
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 UPDATE crawl.jobs j SET due_at=requested_at,webmaster_requested_at=requested_at
 WHERE j.id=job_id AND j.state='done';
 IF NOT FOUND THEN RAISE EXCEPTION 'recrawl job changed'; END IF;
 UPDATE workspace.recrawl_budget SET budget_day=today,used=used_count+1 WHERE singleton;
 RETURN 'scheduled';
END $$;
REVOKE ALL ON FUNCTION workspace.request_recrawl(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.request_recrawl(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.request_recrawl(bytea,uuid,uuid,text) TO oly_workspace';
 END IF;
END $$;
COMMIT;
