BEGIN;
-- Prepaid fixed-period access. No automatic debits or client-supplied prices.
CREATE TABLE commercial.offers(
 product text NOT NULL CHECK(product IN ('site_search','business_search')),
 monthly_limit integer NOT NULL CHECK(monthly_limit IN (500,10000,50000)),
 amount_minor integer NOT NULL CHECK(amount_minor BETWEEN 100 AND 10000000),
 enabled boolean NOT NULL DEFAULT false,
 PRIMARY KEY(product,monthly_limit)
);
CREATE TABLE commercial.orders(
 id uuid PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 product text NOT NULL CHECK(product IN ('site_search','business_search')),
 monthly_limit integer NOT NULL CHECK(monthly_limit IN (500,10000,50000)),
 amount_minor integer NOT NULL CHECK(amount_minor BETWEEN 100 AND 10000000),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 due_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 provider_id text UNIQUE CHECK(provider_id ~ '^[a-f0-9-]{36}$'),
 checkout_url text NOT NULL DEFAULT '' CHECK(octet_length(checkout_url)<=2048),
 state text NOT NULL DEFAULT 'new' CHECK(state IN ('new','pending','paid','canceled','refunded','review')),
 refunded_minor integer NOT NULL DEFAULT 0 CHECK(refunded_minor>=0 AND refunded_minor<=amount_minor),
 activated_until timestamptz,
 CHECK(state<>'paid' OR activated_until IS NOT NULL)
);
CREATE UNIQUE INDEX orders_one_open ON commercial.orders(project_id,product) WHERE state IN ('new','pending','review');
CREATE INDEX orders_due ON commercial.orders(due_at,id) WHERE state IN ('new','pending','paid','review','refunded');
CREATE INDEX orders_project ON commercial.orders(project_id,created_at DESC);
CREATE TABLE commercial.payment_audit(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 order_id uuid NOT NULL REFERENCES commercial.orders(id),
 state text NOT NULL CHECK(state IN ('new','pending','paid','canceled','refunded','review')),
 refunded_minor integer NOT NULL CHECK(refunded_minor>=0),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON commercial.offers,commercial.orders,commercial.payment_audit FROM PUBLIC;
GRANT USAGE ON SCHEMA commercial TO oly_workspace_gate;
GRANT SELECT ON commercial.offers,commercial.orders TO oly_workspace_gate;
GRANT INSERT(id,project_id,product,monthly_limit,amount_minor) ON commercial.orders TO oly_workspace_gate;
GRANT SELECT(project_id,product,active_until,revoked_at) ON commercial.entitlements TO oly_workspace_gate;

CREATE FUNCTION workspace.billing_offers(p_session bytea,p_project uuid)
RETURNS TABLE(product text,monthly_limit integer,amount_minor integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT o.product,o.monthly_limit,o.amount_minor FROM commercial.offers o WHERE o.enabled ORDER BY o.product,o.monthly_limit;
END $$;
REVOKE ALL ON FUNCTION workspace.billing_offers(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.billing_offers(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.billing_orders(p_session bytea,p_project uuid)
RETURNS TABLE(id uuid,product text,monthly_limit integer,amount_minor integer,state text,checkout_url text,created_at timestamptz,activated_until timestamptz,refunded_minor integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT o.id,o.product,o.monthly_limit,o.amount_minor,o.state,CASE WHEN o.state='pending' THEN o.checkout_url ELSE '' END,o.created_at,o.activated_until,o.refunded_minor
 FROM commercial.orders o WHERE o.project_id=p_project ORDER BY o.created_at DESC,o.id LIMIT 50;
END $$;
REVOKE ALL ON FUNCTION workspace.billing_orders(bytea,uuid) FROM PUBLIC;
ALTER FUNCTION workspace.billing_orders(bytea,uuid) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.create_billing_order(p_session bytea,p_project uuid,p_id uuid,p_product text,p_limit integer,p_amount integer) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actual uuid; price integer;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN RAISE EXCEPTION 'read committed required'; END IF;
 PERFORM workspace.team_owner(p_session,p_project);
 IF p_id IS NULL OR p_product IS NULL OR p_product NOT IN ('site_search','business_search') OR p_limit IS NULL OR p_limit NOT IN (500,10000,50000) THEN RAISE EXCEPTION 'invalid offer'; END IF;
 SELECT o.id INTO actual FROM commercial.orders o WHERE o.project_id=p_project AND o.product=p_product AND o.state IN ('new','pending','review');
 IF actual IS NOT NULL THEN RETURN actual; END IF;
 IF EXISTS(SELECT 1 FROM commercial.entitlements e WHERE e.project_id=p_project AND e.product=p_product AND e.revoked_at IS NULL AND e.active_until>clock_timestamp()) THEN RAISE EXCEPTION 'current plan active'; END IF;
 SELECT o.amount_minor INTO price FROM commercial.offers o WHERE o.product=p_product AND o.monthly_limit=p_limit AND o.enabled;
 IF price IS NULL OR price IS DISTINCT FROM p_amount THEN RAISE EXCEPTION 'offer changed'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,56);
 IF (SELECT count(*) FROM commercial.orders o WHERE o.state IN ('new','pending','review'))>=1000 OR
 (SELECT count(*) FROM commercial.orders o WHERE o.project_id=p_project AND o.created_at>clock_timestamp()-interval '24 hours')>=5 THEN RAISE EXCEPTION 'order capacity reached'; END IF;
 INSERT INTO commercial.orders(id,project_id,product,monthly_limit,amount_minor) VALUES(p_id,p_project,p_product,p_limit,price);
 RETURN p_id;
END $$;
REVOKE ALL ON FUNCTION workspace.create_billing_order(bytea,uuid,uuid,text,integer,integer) FROM PUBLIC;
ALTER FUNCTION workspace.create_billing_order(bytea,uuid,uuid,text,integer,integer) OWNER TO oly_workspace_gate;

GRANT SELECT,INSERT,UPDATE(amount_minor,enabled) ON commercial.offers TO oly_plan_gate;
CREATE FUNCTION commercial.set_offer(p_product text,p_limit integer,p_amount integer,p_enabled boolean) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_product IS NULL OR p_product NOT IN ('site_search','business_search') OR p_limit IS NULL OR p_limit NOT IN (500,10000,50000) OR p_amount IS NULL OR p_amount NOT BETWEEN 100 AND 10000000 OR p_enabled IS NULL THEN RAISE EXCEPTION 'invalid offer'; END IF;
 INSERT INTO commercial.offers(product,monthly_limit,amount_minor,enabled) VALUES(p_product,p_limit,p_amount,p_enabled)
 ON CONFLICT(product,monthly_limit) DO UPDATE SET amount_minor=excluded.amount_minor,enabled=excluded.enabled;
END $$;
REVOKE ALL ON FUNCTION commercial.set_offer(text,integer,integer,boolean) FROM PUBLIC;
ALTER FUNCTION commercial.set_offer(text,integer,integer,boolean) OWNER TO oly_plan_gate;

CREATE ROLE oly_billing_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA commercial TO oly_billing_gate;
GRANT SELECT,UPDATE(provider_id,checkout_url,state,refunded_minor,activated_until,due_at) ON commercial.orders TO oly_billing_gate;
GRANT SELECT,INSERT,UPDATE(active_until,revoked_at,monthly_limit,grant_reference) ON commercial.entitlements TO oly_billing_gate;
GRANT INSERT(order_id,state,refunded_minor) ON commercial.payment_audit TO oly_billing_gate;
GRANT USAGE ON SEQUENCE commercial.payment_audit_id_seq TO oly_billing_gate;
-- Called only by the isolated trusted provider client after independent GET/POST.
CREATE FUNCTION commercial.record_payment(p_id uuid,p_provider text,p_status text,p_url text,p_refunded integer) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o commercial.orders%ROWTYPE; target text; expiry timestamptz; ref text;
BEGIN
 SELECT * INTO o FROM commercial.orders WHERE id=p_id FOR UPDATE;
 IF NOT FOUND OR p_status IS NULL OR p_status NOT IN ('pending','succeeded','canceled','review') OR p_url IS NULL OR octet_length(p_url)>2048
 OR p_refunded IS NULL OR p_refunded<o.refunded_minor OR p_refunded>o.amount_minor OR
 (p_status<>'review' AND (p_provider IS NULL OR p_provider !~ '^[a-f0-9-]{36}$')) OR
 (o.provider_id IS NOT NULL AND o.provider_id IS DISTINCT FROM p_provider) THEN RAISE EXCEPTION 'payment mismatch'; END IF;
 IF o.state='canceled' OR o.state='refunded' AND p_refunded=o.refunded_minor THEN RETURN; END IF;
 target:=o.state; expiry:=o.activated_until;ref:='yookassa:'||o.id::text;
 IF p_status='review' THEN
  IF o.state<>'paid' THEN target:='review'; END IF;
 ELSIF p_refunded>0 THEN
  target:='refunded';
  UPDATE commercial.entitlements SET revoked_at=coalesce(revoked_at,clock_timestamp()) WHERE project_id=o.project_id AND product=o.product AND grant_reference=ref;
 ELSIF p_status='succeeded' THEN
  IF o.state='paid' THEN target:='paid';
  ELSE
   expiry:=clock_timestamp()+interval '30 days';
   INSERT INTO commercial.entitlements(project_id,product,active_until,monthly_limit,grant_reference)
   VALUES(o.project_id,o.product,expiry,o.monthly_limit,ref)
   ON CONFLICT(project_id,product) DO UPDATE SET active_until=excluded.active_until,monthly_limit=excluded.monthly_limit,grant_reference=excluded.grant_reference,revoked_at=NULL
   WHERE commercial.entitlements.revoked_at IS NOT NULL OR commercial.entitlements.active_until<=clock_timestamp();
   IF FOUND THEN target:='paid'; ELSE target:='review';expiry:=NULL; END IF;
  END IF;
 ELSIF o.state<>'paid' THEN
  target:=CASE WHEN p_status='canceled' THEN 'canceled' ELSE 'pending' END;
 END IF;
 UPDATE commercial.orders SET provider_id=coalesce(o.provider_id,p_provider),state=target,
 checkout_url=CASE WHEN target='pending' THEN p_url ELSE '' END,refunded_minor=p_refunded,activated_until=expiry,
 due_at=clock_timestamp()+CASE WHEN target='paid' THEN interval '12 hours' ELSE interval '1 minute' END WHERE id=o.id;
 IF target<>o.state OR p_refunded<>o.refunded_minor THEN INSERT INTO commercial.payment_audit(order_id,state,refunded_minor) VALUES(o.id,target,p_refunded); END IF;
END $$;
REVOKE ALL ON FUNCTION commercial.record_payment(uuid,text,text,text,integer) FROM PUBLIC;
ALTER FUNCTION commercial.record_payment(uuid,text,text,text,integer) OWNER TO oly_billing_gate;

CREATE FUNCTION commercial.wake_payment(p_provider text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_provider IS NULL OR p_provider !~ '^[a-f0-9-]{36}$' THEN RETURN; END IF;
 UPDATE commercial.orders SET due_at=least(due_at,clock_timestamp()) WHERE provider_id=p_provider AND state IN ('new','pending','paid','review','refunded');
END $$;
REVOKE ALL ON FUNCTION commercial.wake_payment(text) FROM PUBLIC;
ALTER FUNCTION commercial.wake_payment(text) OWNER TO oly_billing_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.billing_offers(bytea,uuid),workspace.billing_orders(bytea,uuid),workspace.create_billing_order(bytea,uuid,uuid,text,integer,integer) TO oly_workspace';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_plan_admin') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION commercial.set_offer(text,integer,integer,boolean) TO oly_plan_admin';
 END IF;
END $$;
COMMIT;
