BEGIN;
CREATE ROLE oly_plan_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial TO oly_plan_gate;
GRANT SELECT,INSERT,UPDATE(active_until,revoked_at,monthly_limit,grant_reference) ON commercial.entitlements TO oly_plan_gate;
CREATE TABLE commercial.plan_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 product text NOT NULL CHECK(product IN ('site_search','business_search')),
 action text NOT NULL CHECK(action IN ('grant','revoke')),
 reference text NOT NULL CHECK(octet_length(reference) BETWEEN 1 AND 512),
 active_until timestamptz NOT NULL,
 monthly_limit integer NOT NULL,
 actor text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX plan_audit_project ON commercial.plan_audit(project_id,id DESC);
GRANT INSERT(project_id,product,action,reference,active_until,monthly_limit,actor) ON commercial.plan_audit TO oly_plan_gate;
GRANT USAGE ON SEQUENCE commercial.plan_audit_id_seq TO oly_plan_gate;
CREATE FUNCTION commercial.set_plan(p_project uuid,p_product text,p_enable boolean,p_until timestamptz,p_limit integer,p_reference text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v_until timestamptz; v_limit integer;
BEGIN
 IF p_project IS NULL OR p_product IS NULL OR p_product NOT IN ('site_search','business_search') OR p_enable IS NULL
 OR p_reference IS NULL OR octet_length(btrim(p_reference)) NOT BETWEEN 1 AND 512 THEN RAISE EXCEPTION 'invalid plan'; END IF;
 IF p_enable THEN
  IF p_until IS NULL OR p_until<=clock_timestamp() OR p_until>clock_timestamp()+interval '366 days'
  OR p_limit IS NULL OR p_limit NOT IN (500,10000,50000) THEN RAISE EXCEPTION 'invalid grant bounds'; END IF;
  -- Renew or change a reviewed grant. Never reset usage for current month.
  INSERT INTO commercial.entitlements(project_id,product,active_until,monthly_limit,grant_reference)
  VALUES(p_project,p_product,p_until,p_limit,btrim(p_reference))
  ON CONFLICT(project_id,product) DO UPDATE SET active_until=excluded.active_until,
   monthly_limit=excluded.monthly_limit,grant_reference=excluded.grant_reference,revoked_at=NULL
  RETURNING active_until,monthly_limit INTO v_until,v_limit;
 ELSE
  UPDATE commercial.entitlements SET revoked_at=coalesce(revoked_at,clock_timestamp()),grant_reference=btrim(p_reference)
  WHERE project_id=p_project AND product=p_product RETURNING active_until,monthly_limit INTO v_until,v_limit;
  IF NOT FOUND THEN RAISE EXCEPTION 'plan not found'; END IF;
 END IF;
 INSERT INTO commercial.plan_audit(project_id,product,action,reference,active_until,monthly_limit,actor)
 VALUES(p_project,p_product,CASE WHEN p_enable THEN 'grant' ELSE 'revoke' END,btrim(p_reference),v_until,v_limit,session_user);
END $$;
REVOKE ALL ON FUNCTION commercial.set_plan(uuid,text,boolean,timestamptz,integer,text) FROM PUBLIC;
ALTER FUNCTION commercial.set_plan(uuid,text,boolean,timestamptz,integer,text) OWNER TO oly_plan_gate;
COMMIT;
