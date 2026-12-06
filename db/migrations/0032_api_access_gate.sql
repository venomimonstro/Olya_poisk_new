BEGIN;
CREATE ROLE oly_api_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial,analytics TO oly_api_gate;
GRANT SELECT ON commercial.api_keys,commercial.entitlements,commercial.api_budget TO oly_api_gate;
GRANT UPDATE(revoked_at) ON commercial.api_keys TO oly_api_gate;
GRANT UPDATE(budget_month,used) ON commercial.entitlements TO oly_api_gate;
GRANT UPDATE(budget_day,used) ON commercial.api_budget TO oly_api_gate;
GRANT EXECUTE ON FUNCTION analytics.property_eligible(uuid,uuid,text) TO oly_api_gate;
CREATE FUNCTION commercial.authorize(p_id text,p_digest bytea,p_product text,p_charge boolean)
RETURNS TABLE(status text,project_id uuid,origin text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE k commercial.api_keys%ROWTYPE; e commercial.entitlements%ROWTYPE;
 b commercial.api_budget%ROWTYPE; today date; this_month date;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{16}$' OR octet_length(p_digest) IS DISTINCT FROM 32
 OR p_product IS NULL OR p_product NOT IN ('site_search','business_search') OR p_charge IS NULL
 THEN RETURN QUERY SELECT 'denied'::text,NULL::uuid,''::text; RETURN; END IF;
 SELECT a.* INTO k FROM commercial.api_keys a WHERE a.id=p_id AND a.product=p_product
 AND a.revoked_at IS NULL AND a.expires_at>clock_timestamp() FOR SHARE;
 IF NOT FOUND OR k.digest IS DISTINCT FROM p_digest THEN RETURN QUERY SELECT 'denied'::text,NULL::uuid,''::text; RETURN; END IF;
 SELECT a.* INTO e FROM commercial.entitlements a WHERE a.project_id=k.project_id AND a.product=k.product
 AND a.revoked_at IS NULL AND a.active_until>clock_timestamp() FOR UPDATE;
 IF NOT FOUND THEN RETURN QUERY SELECT 'denied'::text,NULL::uuid,''::text; RETURN; END IF;
 IF k.product='site_search' AND NOT analytics.property_eligible(k.property_id,k.project_id,k.origin)
 THEN RETURN QUERY SELECT 'denied'::text,NULL::uuid,''::text; RETURN; END IF;
 IF p_charge THEN
  SELECT a.* INTO b FROM commercial.api_budget a WHERE a.singleton FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'api budget unavailable'; END IF;
  today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
  this_month:=date_trunc('month',today::timestamp)::date;
  IF today<b.budget_day OR this_month<e.budget_month THEN RAISE EXCEPTION 'api clock rollback'; END IF;
  IF today>b.budget_day THEN b.used:=0; END IF;
  IF this_month>e.budget_month THEN e.used:=0; END IF;
  IF b.used>=b.daily_limit OR e.used>=e.monthly_limit THEN RETURN QUERY SELECT 'quota'::text,NULL::uuid,''::text; RETURN; END IF;
  IF k.expires_at<=clock_timestamp() OR e.active_until<=clock_timestamp() THEN RETURN QUERY SELECT 'denied'::text,NULL::uuid,''::text; RETURN; END IF;
  UPDATE commercial.entitlements a SET budget_month=this_month,used=e.used+1 WHERE a.project_id=k.project_id AND a.product=k.product;
  UPDATE commercial.api_budget SET budget_day=today,used=b.used+1 WHERE singleton;
 END IF;
 RETURN QUERY SELECT 'ok'::text,k.project_id,coalesce(k.origin,'');
END $$;
REVOKE ALL ON FUNCTION commercial.authorize(text,bytea,text,boolean) FROM PUBLIC;
ALTER FUNCTION commercial.authorize(text,bytea,text,boolean) OWNER TO oly_api_gate;
COMMIT;
