BEGIN;
GRANT SELECT(counter_id,kind,key,active),UPDATE(active) ON analytics.keys TO oly_metrics_verifier;
CREATE FUNCTION analytics.key_enabled(p_counter text,p_kind text,p_key text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE enabled boolean;
BEGIN
 SELECT active INTO enabled FROM analytics.keys
 WHERE counter_id=p_counter AND kind=p_kind AND key=p_key FOR SHARE;
 RETURN coalesce(enabled,false);
END $$;
REVOKE ALL ON FUNCTION analytics.key_enabled(text,text,text) FROM PUBLIC;
ALTER FUNCTION analytics.key_enabled(text,text,text) OWNER TO oly_metrics_verifier;
COMMIT;
