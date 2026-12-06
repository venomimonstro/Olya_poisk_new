BEGIN;
GRANT USAGE ON SCHEMA commercial TO oly_workspace_gate;
GRANT SELECT(project_id,product,active_until,revoked_at,monthly_limit,budget_month,used),UPDATE(used) ON commercial.entitlements TO oly_workspace_gate;
GRANT SELECT(id,project_id,product,property_id,origin,expires_at,revoked_at,created_at),
 INSERT(id,digest,project_id,product,property_id,origin,expires_at),UPDATE(revoked_at) ON commercial.api_keys TO oly_workspace_gate;
CREATE INDEX api_keys_project ON commercial.api_keys(project_id,created_at DESC,id);
CREATE FUNCTION workspace.api_plans(p_session bytea,p_project uuid)
RETURNS TABLE(product text,active boolean,active_until timestamptz,monthly_limit integer,used integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT e.product,e.revoked_at IS NULL AND e.active_until>clock_timestamp(),e.active_until,e.monthly_limit,
 CASE WHEN e.budget_month=date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC')::date THEN e.used ELSE 0 END
 FROM commercial.entitlements e WHERE e.project_id=p_project ORDER BY e.product;
END $$;
REVOKE ALL ON FUNCTION workspace.api_plans(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.api_plans(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.api_keys(p_session bytea,p_project uuid)
RETURNS TABLE(id text,product text,origin text,expires_at timestamptz,active boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT k.id,k.product,coalesce(k.origin,''),k.expires_at,
 k.revoked_at IS NULL AND k.expires_at>clock_timestamp() AND e.revoked_at IS NULL AND e.active_until>clock_timestamp()
 AND (k.product='business_search' OR EXISTS(
 SELECT 1 FROM workspace.properties p WHERE p.id=k.property_id AND p.project_id=p_project AND p.origin=k.origin
 AND p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp()))
 FROM commercial.api_keys k JOIN commercial.entitlements e ON e.project_id=k.project_id AND e.product=k.product
 WHERE k.project_id=p_project ORDER BY k.created_at DESC,k.id LIMIT 100;
END $$;
REVOKE ALL ON FUNCTION workspace.api_keys(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.api_keys(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.issue_api_key(p_session bytea,p_project uuid,p_product text,p_property uuid,p_id text,p_digest bytea) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v_until timestamptz; v_origin text; v_verified_until timestamptz;
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 IF p_product IS NULL OR p_product NOT IN ('site_search','business_search') OR p_id IS NULL OR p_id !~ '^[a-f0-9]{16}$'
 OR octet_length(p_digest) IS DISTINCT FROM 32 OR (p_product='site_search') IS DISTINCT FROM (p_property IS NOT NULL)
 THEN RAISE EXCEPTION 'invalid key scope'; END IF;
 SELECT e.active_until INTO v_until FROM commercial.entitlements e WHERE e.project_id=p_project AND e.product=p_product
 AND e.revoked_at IS NULL AND e.active_until>clock_timestamp() FOR SHARE;
 IF v_until IS NULL THEN RAISE EXCEPTION 'no active entitlement' USING ERRCODE='42501'; END IF;
 IF p_product='site_search' THEN
  SELECT p.origin,p.verification_expires_at INTO v_origin,v_verified_until FROM workspace.properties p
  WHERE p.id=p_property AND p.project_id=p_project AND p.revoked_at IS NULL
  AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp() FOR SHARE;
  IF v_origin IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 END IF;
 IF (SELECT count(*) FROM commercial.api_keys k WHERE k.project_id=p_project)>=100 OR
 (SELECT count(*) FROM commercial.api_keys k WHERE k.project_id=p_project AND k.product=p_product AND k.revoked_at IS NULL AND k.expires_at>clock_timestamp())>=5
 THEN RAISE EXCEPTION 'key capacity reached'; END IF;
 INSERT INTO commercial.api_keys(id,digest,project_id,product,property_id,origin,expires_at)
 VALUES(p_id,p_digest,p_project,p_product,p_property,v_origin,least(v_until,v_verified_until,clock_timestamp()+interval '30 days'));
 RETURN p_id;
END $$;
REVOKE ALL ON FUNCTION workspace.issue_api_key(bytea,uuid,text,uuid,text,bytea) FROM PUBLIC;
ALTER FUNCTION workspace.issue_api_key(bytea,uuid,text,uuid,text,bytea) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.revoke_api_key(p_session bytea,p_project uuid,p_id text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{16}$' THEN RAISE EXCEPTION 'invalid key id'; END IF;
 UPDATE commercial.api_keys k SET revoked_at=coalesce(k.revoked_at,clock_timestamp())
 WHERE k.project_id=p_project AND k.id=p_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
END $$;
REVOKE ALL ON FUNCTION workspace.revoke_api_key(bytea,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.revoke_api_key(bytea,uuid,text) OWNER TO oly_workspace_gate;
COMMIT;
