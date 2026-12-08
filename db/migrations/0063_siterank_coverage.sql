BEGIN;
CREATE ROLE oly_rank_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus,crawl TO oly_rank_gate;
GRANT SELECT(id,origin,allowed,index_approved,policy_version) ON crawl.origins TO oly_rank_gate;
GRANT SELECT(origin_id,state) ON crawl.jobs TO oly_rank_gate;
GRANT SELECT(id,origin_id,allowed,crawl_hidden,published_revision_id,policy_version) ON corpus.documents TO oly_rank_gate;
GRANT SELECT(id,document_id,policy_version,origin_policy_version) ON corpus.revisions TO oly_rank_gate;
GRANT SELECT(singleton,version) ON corpus.publication_clock TO oly_rank_gate;
CREATE TABLE corpus.rank_run(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 publication_version bigint NOT NULL CHECK(publication_version>=0),
 observed_at timestamptz NOT NULL,
 evidence_sha256 text NOT NULL CHECK(evidence_sha256 ~ '^[a-f0-9]{64}$'),
 algorithm text NOT NULL CHECK(algorithm='psl-independent-v3')
);
CREATE TABLE corpus.rank_scores(
 origin_id bigint PRIMARY KEY REFERENCES crawl.origins(id),
 authority double precision NOT NULL CHECK(authority BETWEEN 0 AND 1),
 confidence double precision NOT NULL CHECK(confidence BETWEEN 0 AND 1),
 inlinks integer NOT NULL CHECK(inlinks BETWEEN 0 AND 100000),
 CHECK(abs(authority-.5)<=confidence/2+0.000000000001)
);
CREATE TABLE corpus.coverage_daily(
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 day date NOT NULL,
 observed_at timestamptz NOT NULL,
 known bigint NOT NULL CHECK(known>=0),
 pending bigint NOT NULL CHECK(pending BETWEEN 0 AND known),
 failed bigint NOT NULL CHECK(failed BETWEEN 0 AND known),
 documents bigint NOT NULL CHECK(documents>=0),
 published bigint NOT NULL CHECK(published BETWEEN 0 AND documents),
 PRIMARY KEY(origin_id,day)
);
CREATE INDEX coverage_daily_age ON corpus.coverage_daily(day,origin_id);
REVOKE ALL ON corpus.rank_run,corpus.rank_scores,corpus.coverage_daily FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON corpus.rank_run TO oly_rank_gate;
GRANT SELECT,INSERT,DELETE ON corpus.rank_scores,corpus.coverage_daily TO oly_rank_gate;
GRANT SELECT ON corpus.rank_run,corpus.rank_scores,corpus.coverage_daily TO oly_workspace_gate;
GRANT SELECT(singleton,version) ON corpus.publication_clock TO oly_workspace_gate;
-- Trusted calculator only; atomically replace complete diagnostic, never mix generations.
CREATE FUNCTION corpus.save_siterank(p_version bigint,p_observed timestamptz,p_digest text,p_scores jsonb) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE current_version bigint; n integer; actual integer;
BEGIN
 IF p_version IS NULL OR p_version<0 OR p_observed IS NULL OR p_observed>clock_timestamp() OR p_observed<=clock_timestamp()-interval '1 hour'
 OR p_digest IS NULL OR p_digest !~ '^[a-f0-9]{64}$' OR p_scores IS NULL OR jsonb_typeof(p_scores)<>'array' OR octet_length(p_scores::text)>4194304 OR jsonb_array_length(p_scores)>10000 THEN RAISE EXCEPTION 'invalid rank snapshot'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,63);
 SELECT version INTO current_version FROM corpus.publication_clock WHERE singleton;
 IF current_version IS DISTINCT FROM p_version OR EXISTS(SELECT 1 FROM corpus.rank_run WHERE observed_at>=p_observed) THEN RAISE EXCEPTION 'stale rank snapshot'; END IF;
 n:=jsonb_array_length(p_scores);
 DELETE FROM corpus.rank_scores;
 INSERT INTO corpus.rank_scores(origin_id,authority,confidence,inlinks)
 SELECT s.origin_id,s.authority,s.confidence,s.inlinks
 FROM jsonb_to_recordset(p_scores) AS s(origin_id bigint,authority double precision,confidence double precision,inlinks integer)
 JOIN crawl.origins o ON o.id=s.origin_id AND o.allowed AND o.index_approved;
 GET DIAGNOSTICS actual=ROW_COUNT;
 IF actual<>n THEN RAISE EXCEPTION 'incomplete rank snapshot'; END IF;
 INSERT INTO corpus.rank_run(singleton,publication_version,observed_at,evidence_sha256,algorithm) VALUES(true,p_version,p_observed,p_digest,'psl-independent-v3')
 ON CONFLICT(singleton) DO UPDATE SET publication_version=excluded.publication_version,observed_at=excluded.observed_at,evidence_sha256=excluded.evidence_sha256,algorithm=excluded.algorithm;
 RETURN actual;
END $$;
REVOKE ALL ON FUNCTION corpus.save_siterank(bigint,timestamptz,text,jsonb) FROM PUBLIC;
ALTER FUNCTION corpus.save_siterank(bigint,timestamptz,text,jsonb) OWNER TO oly_rank_gate;
-- Bounded daily collection: missing days are missing, not synthetic zeros.
CREATE FUNCTION corpus.collect_coverage(p_limit integer) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE today date; sample_at timestamptz; n integer;
BEGIN
 IF p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 100 THEN RAISE EXCEPTION 'invalid coverage batch'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,64) THEN RETURN 0; END IF;
 sample_at:=clock_timestamp();today:=(sample_at AT TIME ZONE 'UTC')::date;
 DELETE FROM corpus.coverage_daily c USING (
 SELECT origin_id,day FROM corpus.coverage_daily WHERE day<today-89 ORDER BY day,origin_id LIMIT 2000
 ) old WHERE c.origin_id=old.origin_id AND c.day=old.day;
 INSERT INTO corpus.coverage_daily(origin_id,day,observed_at,known,pending,failed,documents,published)
 SELECT o.id,today,sample_at,j.total,j.pending,j.failed,d.total,d.visible
 FROM (SELECT src.id,src.policy_version FROM crawl.origins src
 WHERE src.allowed AND src.index_approved AND NOT EXISTS(SELECT 1 FROM corpus.coverage_daily c WHERE c.origin_id=src.id AND c.day=today)
 ORDER BY src.id LIMIT p_limit) o
 CROSS JOIN LATERAL (SELECT count(*) total,count(*) FILTER(WHERE state IN ('queued','leased')) pending,count(*) FILTER(WHERE state='failed') failed FROM crawl.jobs WHERE origin_id=o.id) j
 CROSS JOIN LATERAL (SELECT count(*) total,count(*) FILTER(WHERE doc.allowed AND NOT doc.crawl_hidden AND rev.id IS NOT NULL AND rev.policy_version=doc.policy_version AND rev.origin_policy_version=o.policy_version) visible
 FROM corpus.documents doc LEFT JOIN corpus.revisions rev ON rev.document_id=doc.id AND rev.id=doc.published_revision_id WHERE doc.origin_id=o.id) d
 ON CONFLICT(origin_id,day) DO NOTHING;
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;
REVOKE ALL ON FUNCTION corpus.collect_coverage(integer) FROM PUBLIC;
ALTER FUNCTION corpus.collect_coverage(integer) OWNER TO oly_rank_gate;
CREATE FUNCTION workspace.site_rank_report(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(authority double precision,confidence double precision,inlinks integer,observed_at timestamptz,active boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT s.authority,s.confidence,s.inlinks,r.observed_at,
 (r.publication_version=c.version AND r.observed_at<=clock_timestamp() AND r.observed_at>clock_timestamp()-interval '1 hour')
 FROM crawl.origins o JOIN corpus.rank_scores s ON s.origin_id=o.id CROSS JOIN corpus.rank_run r CROSS JOIN corpus.publication_clock c
 WHERE o.origin=scope AND o.allowed AND o.index_approved AND r.singleton AND c.singleton;
END $$;
REVOKE ALL ON FUNCTION workspace.site_rank_report(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.site_rank_report(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.coverage_history(p_session bytea,p_project uuid,p_property uuid,p_days integer)
RETURNS TABLE(day date,observed_at timestamptz,known bigint,pending bigint,failed bigint,documents bigint,published bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text; today date;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_days IS NULL OR p_days NOT IN (7,30,90) THEN RAISE EXCEPTION 'invalid period'; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 RETURN QUERY SELECT h.day,h.observed_at,h.known,h.pending,h.failed,h.documents,h.published
 FROM corpus.coverage_daily h JOIN crawl.origins o ON o.id=h.origin_id WHERE o.origin=scope AND h.day BETWEEN today-p_days+1 AND today ORDER BY h.day;
END $$;
REVOKE ALL ON FUNCTION workspace.coverage_history(bytea,uuid,uuid,integer) FROM PUBLIC;
ALTER FUNCTION workspace.coverage_history(bytea,uuid,uuid,integer) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.site_rank_report(bytea,uuid,uuid),workspace.coverage_history(bytea,uuid,uuid,integer) TO oly_workspace';
 END IF;
END $$;
COMMIT;
