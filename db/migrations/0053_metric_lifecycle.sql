BEGIN;
-- State changes preserve existing observations, quotas and registered identities.
GRANT UPDATE(active) ON analytics.counters,analytics.keys TO oly_workspace_gate;

CREATE FUNCTION workspace.set_metric_state(p_session bytea,p_project uuid,p_property uuid,p_kind text,p_key text,p_active boolean)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE counter text;
BEGIN
 IF p_active IS NULL OR p_kind IS NULL OR p_key IS NULL OR NOT
 ((p_kind='' AND p_key='') OR (p_kind IN ('pageview','goal') AND p_key ~ '^[a-z][a-z0-9_-]{0,47}$'))
 THEN RAISE EXCEPTION 'invalid metric state'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 -- Serialize with collection; FOR NO KEY UPDATE is compatible with FK key-share.
 SELECT c.id INTO counter FROM analytics.counters c
 WHERE c.property_id=p_property AND c.project_id=p_project FOR NO KEY UPDATE;
 IF counter IS NULL THEN RAISE EXCEPTION 'counter unavailable'; END IF;
 PERFORM workspace.metrics_owner_scope(p_session,p_project,p_property);
 IF p_kind='' THEN
  UPDATE analytics.counters SET active=p_active WHERE id=counter;
 ELSE
  UPDATE analytics.keys SET active=p_active WHERE counter_id=counter AND kind=p_kind AND key=p_key;
  IF NOT FOUND THEN RAISE EXCEPTION 'metric key unavailable'; END IF;
 END IF;
END $$;
REVOKE ALL ON FUNCTION workspace.set_metric_state(bytea,uuid,uuid,text,text,boolean) FROM PUBLIC;
ALTER FUNCTION workspace.set_metric_state(bytea,uuid,uuid,text,text,boolean) OWNER TO oly_workspace_gate;

CREATE FUNCTION workspace.metric_key_report(p_session bytea,p_project uuid,p_property uuid,p_days integer)
RETURNS TABLE(kind text,key text,active boolean,events bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE today date;
BEGIN
 PERFORM workspace.report_scope(p_session,p_project,p_property);
 IF p_days IS NULL OR p_days NOT IN (7,30,90) THEN RAISE EXCEPTION 'invalid report period'; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 RETURN QUERY SELECT k.kind,k.key,k.active,coalesce(sum(d.events),0)::bigint
 FROM analytics.counters c JOIN analytics.keys k ON k.counter_id=c.id
 LEFT JOIN analytics.daily d ON d.counter_id=k.counter_id AND d.kind=k.kind AND d.key=k.key
 AND d.day BETWEEN today-p_days+1 AND today
 WHERE c.property_id=p_property AND c.project_id=p_project
 GROUP BY k.kind,k.key,k.active ORDER BY k.kind,k.key LIMIT 33;
END $$;
REVOKE ALL ON FUNCTION workspace.metric_key_report(bytea,uuid,uuid,integer) FROM PUBLIC;
ALTER FUNCTION workspace.metric_key_report(bytea,uuid,uuid,integer) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.set_metric_state(bytea,uuid,uuid,text,text,boolean),workspace.metric_key_report(bytea,uuid,uuid,integer) TO oly_workspace';
 END IF;
END $$;
COMMIT;
