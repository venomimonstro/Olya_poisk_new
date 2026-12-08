BEGIN;
-- Ownership is not crawl permission. Review requests never mutate crawl.origins.
CREATE TABLE workspace.source_reviews(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 property_id uuid NOT NULL,
 project_id uuid NOT NULL,
 requested_by uuid NOT NULL REFERENCES identity.accounts(id),
 requested_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 decision text NOT NULL DEFAULT 'pending' CHECK(decision IN ('pending','accepted','rejected','expired')),
 decided_at timestamptz,
 decided_by text,
 note text NOT NULL DEFAULT '' CHECK(octet_length(note)<=512),
 FOREIGN KEY(property_id,project_id) REFERENCES workspace.properties(id,project_id),
 CHECK((decision='pending')=(decided_at IS NULL)),
 CHECK((decided_at IS NULL)=(decided_by IS NULL))
);
CREATE UNIQUE INDEX source_reviews_pending ON workspace.source_reviews(property_id) WHERE decision='pending';
CREATE INDEX source_reviews_property ON workspace.source_reviews(property_id,id DESC);
CREATE INDEX source_reviews_queue ON workspace.source_reviews(id) WHERE decision='pending';
REVOKE ALL ON workspace.source_reviews FROM PUBLIC;
GRANT SELECT,INSERT(property_id,project_id,requested_by),UPDATE(decision,decided_at,decided_by,note) ON workspace.source_reviews TO oly_workspace_gate;
GRANT USAGE ON SEQUENCE workspace.source_reviews_id_seq TO oly_workspace_gate;

CREATE FUNCTION workspace.request_source_review(p_session bytea,p_project uuid,p_property uuid) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; scope text;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN RAISE EXCEPTION 'review submission requires read committed'; END IF;
 actor:=workspace.team_owner(p_session,p_project);
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin=scope AND o.allowed AND o.index_approved) THEN RETURN 'already_approved'; END IF;
 -- Global queue serialization and per-property cooldown; no crawl budget bypass.
 PERFORM pg_advisory_xact_lock(187823106,54);
 IF EXISTS(SELECT 1 FROM workspace.source_reviews r WHERE r.property_id=p_property AND r.decision='pending') THEN RETURN 'pending'; END IF;
 IF EXISTS(SELECT 1 FROM workspace.source_reviews r WHERE r.property_id=p_property AND r.requested_at>clock_timestamp()-interval '24 hours') THEN RETURN 'cooldown'; END IF;
 IF (SELECT count(*) FROM workspace.source_reviews r WHERE r.decision='pending')>=1000 THEN RETURN 'capacity'; END IF;
 IF (SELECT count(*) FROM workspace.source_reviews r WHERE r.property_id=p_property)>=100 THEN RETURN 'capacity'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 INSERT INTO workspace.source_reviews(property_id,project_id,requested_by) VALUES(p_property,p_project,actor);
 RETURN 'queued';
END $$;
REVOKE ALL ON FUNCTION workspace.request_source_review(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.request_source_review(bytea,uuid,uuid) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.property_reviews(p_session bytea,p_project uuid)
RETURNS TABLE(property_id uuid,source_state text,review_id bigint,decision text,requested_at timestamptz,decided_at timestamptz,note text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 PERFORM 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor AND m.revoked_at IS NULL AND m.role IN ('owner','seo','analyst') FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY SELECT p.id,CASE WHEN o.id IS NULL THEN 'unknown' WHEN o.allowed AND o.index_approved THEN 'approved' ELSE 'blocked' END,
 r.id,coalesce(r.decision,'none'),r.requested_at,r.decided_at,coalesce(r.note,'')
 FROM workspace.properties p LEFT JOIN crawl.origins o ON o.origin=p.origin
 LEFT JOIN LATERAL (SELECT sr.* FROM workspace.source_reviews sr WHERE sr.property_id=p.id AND sr.project_id=p.project_id ORDER BY sr.id DESC LIMIT 1) r ON true
 WHERE p.project_id=p_project AND p.revoked_at IS NULL ORDER BY p.id LIMIT 21;
END $$;
REVOKE ALL ON FUNCTION workspace.property_reviews(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.property_reviews(bytea,uuid) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.pending_source_reviews(p_after bigint,p_limit integer)
RETURNS TABLE(id bigint,origin text,requested_at timestamptz,verified boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_after IS NULL OR p_after<0 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 100 THEN RAISE EXCEPTION 'invalid page'; END IF;
 RETURN QUERY SELECT r.id,p.origin,r.requested_at,(p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp())
 FROM workspace.source_reviews r JOIN workspace.properties p ON p.id=r.property_id AND p.project_id=r.project_id
 WHERE r.decision='pending' AND r.id>p_after ORDER BY r.id LIMIT p_limit;
END $$;
REVOKE ALL ON FUNCTION workspace.pending_source_reviews(bigint,integer) FROM PUBLIC;
ALTER FUNCTION workspace.pending_source_reviews(bigint,integer) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.decide_source_review(p_id bigint,p_decision text,p_note text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE prop uuid; project uuid; scope text; eligible boolean; actual text;
BEGIN
 IF p_id IS NULL OR p_id<1 OR p_decision IS NULL OR p_decision NOT IN ('accepted','rejected') OR p_note IS NULL OR octet_length(btrim(p_note)) NOT BETWEEN 1 AND 512 THEN RAISE EXCEPTION 'invalid review'; END IF;
 SELECT r.property_id,r.project_id INTO prop,project FROM workspace.source_reviews r WHERE r.id=p_id AND r.decision='pending';
 IF prop IS NULL THEN RAISE EXCEPTION 'review no longer pending'; END IF;
 SELECT p.origin,(p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp()) INTO scope,eligible
 FROM workspace.properties p WHERE p.id=prop AND p.project_id=project FOR SHARE;
 IF scope IS NULL THEN RAISE EXCEPTION 'property unavailable'; END IF;
 actual:=p_decision;
 IF NOT eligible THEN actual:='expired'; END IF;
 IF actual='accepted' AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin=scope AND o.allowed AND o.index_approved) THEN RAISE EXCEPTION 'source must be independently approved'; END IF;
 UPDATE workspace.source_reviews r SET decision=actual,decided_at=clock_timestamp(),decided_by=session_user,note=btrim(p_note)
 WHERE r.id=p_id AND r.decision='pending';
 IF NOT FOUND THEN RAISE EXCEPTION 'review no longer pending'; END IF;
 RETURN actual;
END $$;
REVOKE ALL ON FUNCTION workspace.decide_source_review(bigint,text,text) FROM PUBLIC;
ALTER FUNCTION workspace.decide_source_review(bigint,text,text) OWNER TO oly_workspace_gate;

-- Bounded sampled backlinks, only currently eligible publication evidence.
GRANT SELECT ON corpus.current_link_evidence TO oly_workspace_gate;
CREATE FUNCTION workspace.backlink_report(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(origin text,observed_pages bigint,partial boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY WITH sample AS MATERIALIZED (
  SELECT e.from_origin_id,e.document_id FROM corpus.current_link_evidence e
  JOIN crawl.origins t ON t.id=e.to_origin_id WHERE t.origin=scope
  ORDER BY e.from_origin_id,e.document_id LIMIT 1001
 ), groups AS (
  SELECT s.from_origin_id,count(DISTINCT s.document_id) AS n FROM sample s GROUP BY s.from_origin_id
 ), top_groups AS (
  SELECT g.from_origin_id,g.n FROM groups g ORDER BY g.n DESC,g.from_origin_id LIMIT 50
 )
 SELECT o.origin,g.n,((SELECT count(*) FROM sample)>1000 OR (SELECT count(*) FROM groups)>50)
 FROM top_groups g JOIN crawl.origins o ON o.id=g.from_origin_id ORDER BY g.n DESC,o.origin;
END $$;
REVOKE ALL ON FUNCTION workspace.backlink_report(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.backlink_report(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.request_source_review(bytea,uuid,uuid),workspace.property_reviews(bytea,uuid),workspace.backlink_report(bytea,uuid,uuid) TO oly_workspace';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_source_admin') THEN
  EXECUTE 'GRANT USAGE ON SCHEMA workspace TO oly_source_admin';
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.pending_source_reviews(bigint,integer),workspace.decide_source_review(bigint,text,text) TO oly_source_admin';
 END IF;
END $$;
COMMIT;
