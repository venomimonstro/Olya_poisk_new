BEGIN;
-- One counter per verified property in this initial profile.
CREATE UNIQUE INDEX counters_single_property ON analytics.counters(property_id);
GRANT INSERT(id,property_id,project_id,active) ON analytics.counters TO oly_workspace_gate;
GRANT SELECT(counter_id,kind,key,active),INSERT(counter_id,kind,key,active) ON analytics.keys TO oly_workspace_gate;
CREATE FUNCTION workspace.metrics_owner_scope(p_session bytea,p_project uuid,p_property uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid;
BEGIN
 actor:=workspace.session_actor(p_session);
 -- Serialize setup operations for a project; do not lock counter rows
 -- after taking property locks (collector acquires counter first).
 PERFORM 1 FROM workspace.projects p WHERE p.id=p_project FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.memberships m WHERE m.project_id=p_project AND m.account_id=actor
 AND m.role='owner' AND m.revoked_at IS NULL FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM workspace.properties p WHERE p.id=p_property AND p.project_id=p_project
 AND p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp() FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
END $$;
REVOKE ALL ON FUNCTION workspace.metrics_owner_scope(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.metrics_owner_scope(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.create_counter(p_session bytea,p_project uuid,p_property uuid,p_id text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actual text;
BEGIN
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid counter'; END IF;
 SELECT c.id INTO actual FROM analytics.counters c WHERE c.property_id=p_property AND c.project_id=p_project;
 IF actual IS NOT NULL THEN RETURN actual; END IF;
 INSERT INTO analytics.counters(id,property_id,project_id,active) VALUES(p_id,p_property,p_project,true);
 INSERT INTO analytics.keys(counter_id,kind,key,active) VALUES(p_id,'pageview','home',true);
 RETURN p_id;
END $$;
REVOKE ALL ON FUNCTION workspace.create_counter(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.create_counter(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.register_metric_key(p_session bytea,p_project uuid,p_property uuid,p_kind text,p_key text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE counter text;
BEGIN
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 IF p_kind IS NULL OR p_kind NOT IN ('pageview','goal') OR p_key IS NULL OR p_key !~ '^[a-z][a-z0-9_-]{0,47}$' THEN RAISE EXCEPTION 'invalid key'; END IF;
 SELECT c.id INTO counter FROM analytics.counters c WHERE c.property_id=p_property AND c.project_id=p_project AND c.active;
 IF counter IS NULL THEN RAISE EXCEPTION 'counter unavailable'; END IF;
 IF EXISTS(SELECT 1 FROM analytics.keys k WHERE k.counter_id=counter AND k.kind=p_kind AND k.key=p_key) THEN RETURN; END IF;
 IF (SELECT count(*) FROM analytics.keys k WHERE k.counter_id=counter)>=32 THEN RAISE EXCEPTION 'key quota reached'; END IF;
 INSERT INTO analytics.keys(counter_id,kind,key,active) VALUES(counter,p_kind,p_key,true);
END $$;
REVOKE ALL ON FUNCTION workspace.register_metric_key(bytea,uuid,uuid,text,text) FROM PUBLIC;
ALTER FUNCTION workspace.register_metric_key(bytea,uuid,uuid,text,text) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.counter_config(p_session bytea,p_project uuid,p_property uuid)
RETURNS TABLE(counter_id text,active boolean,kind text,key text,key_active boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.report_scope(p_session,p_project,p_property);
 RETURN QUERY SELECT c.id,c.active,k.kind,k.key,k.active
 FROM analytics.counters c JOIN analytics.keys k ON k.counter_id=c.id
 WHERE c.property_id=p_property AND c.project_id=p_project ORDER BY k.kind,k.key LIMIT 32;
END $$;
REVOKE ALL ON FUNCTION workspace.counter_config(bytea,uuid,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.counter_config(bytea,uuid,uuid) OWNER TO oly_workspace_gate;
COMMIT;
