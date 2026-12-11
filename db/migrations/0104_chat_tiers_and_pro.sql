BEGIN;
ALTER TABLE ai.chat_settings ADD COLUMN lite_model text NOT NULL DEFAULT '' CHECK(lite_model='' OR lite_model~'^[a-zA-Z0-9._/-]{1,128}$'),
 ADD COLUMN pro_model text NOT NULL DEFAULT '' CHECK(pro_model='' OR pro_model~'^[a-zA-Z0-9._/-]{1,128}$'),
 ADD COLUMN pro_limit integer NOT NULL DEFAULT 30 CHECK(pro_limit BETWEEN 0 AND 1000),
 ADD COLUMN free_min integer NOT NULL DEFAULT 0, ADD COLUMN free_max integer NOT NULL DEFAULT 1000,
 ADD COLUMN lite_min integer NOT NULL DEFAULT 0, ADD COLUMN lite_max integer NOT NULL DEFAULT 2000,
 ADD COLUMN pro_min integer NOT NULL DEFAULT 0, ADD COLUMN pro_max integer NOT NULL DEFAULT 4000,
 ADD COLUMN pro_price_minor integer NOT NULL DEFAULT 29900 CHECK(pro_price_minor BETWEEN 100 AND 10000000),
 ADD COLUMN pay_enabled boolean NOT NULL DEFAULT false,
 ADD CHECK(free_min BETWEEN 0 AND free_max AND free_max BETWEEN 100 AND 4000),
 ADD CHECK(lite_min BETWEEN 0 AND lite_max AND lite_max BETWEEN 100 AND 4000),
 ADD CHECK(pro_min BETWEEN 0 AND pro_max AND pro_max BETWEEN 100 AND 4000);
-- Account-scoped AI orders reuse the existing verified YooKassa worker.
ALTER TABLE commercial.orders ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE commercial.orders ADD COLUMN account_id uuid REFERENCES identity.accounts(id);
ALTER TABLE commercial.orders DROP CONSTRAINT orders_product_check;
ALTER TABLE commercial.orders ADD CHECK(product IN ('site_search','business_search','ai_pro'));
ALTER TABLE commercial.orders DROP CONSTRAINT orders_monthly_limit_check;
ALTER TABLE commercial.orders ADD CHECK((product='ai_pro' AND monthly_limit=1 AND account_id IS NOT NULL AND project_id IS NULL) OR (product IN ('site_search','business_search') AND monthly_limit IN (500,10000,50000) AND account_id IS NULL AND project_id IS NOT NULL));
CREATE UNIQUE INDEX orders_ai_one_open ON commercial.orders(account_id) WHERE product='ai_pro' AND state IN ('new','pending','review');
CREATE INDEX orders_ai_account ON commercial.orders(account_id,created_at DESC) WHERE product='ai_pro';
-- Operator-controlled readiness, never writable by the public chat role.
CREATE TABLE ai.pro_payment_gate(singleton boolean PRIMARY KEY CHECK(singleton),ready boolean NOT NULL DEFAULT false);
INSERT INTO ai.pro_payment_gate VALUES(true,false);
REVOKE ALL ON ai.pro_payment_gate FROM PUBLIC;
CREATE FUNCTION ai.chat_payment_ready() RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $payment_ready$ SELECT ready FROM ai.pro_payment_gate WHERE singleton $payment_ready$;
REVOKE ALL ON FUNCTION ai.chat_payment_ready() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ai.chat_payment_ready() TO oly_chat;
CREATE FUNCTION ai.chat_pro_active(p_session bytea) RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM commercial.orders o WHERE o.account_id=ai.chat_account(p_session)::uuid AND o.product='ai_pro' AND o.state='paid' AND o.refunded_minor=0 AND o.activated_until>clock_timestamp())
$$;
CREATE FUNCTION ai.chat_pro_latest(p_session bytea) RETURNS TABLE(id uuid,state text,checkout_url text,amount_minor integer) LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT o.id,o.state,CASE WHEN o.state='pending' THEN o.checkout_url ELSE '' END,o.amount_minor FROM commercial.orders o WHERE o.account_id=ai.chat_account(p_session)::uuid AND o.product='ai_pro' ORDER BY o.created_at DESC LIMIT 1
$$;
CREATE FUNCTION ai.chat_create_pro(p_session bytea) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE account uuid; order_id uuid; price integer;
BEGIN
 account:=ai.chat_account(p_session)::uuid;
 IF account IS NULL THEN RAISE EXCEPTION 'verified account required'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,104);
 IF NOT EXISTS(SELECT 1 FROM ai.pro_payment_gate WHERE singleton AND ready) THEN RAISE EXCEPTION 'payment service not enabled'; END IF;
 SELECT pro_price_minor INTO price FROM ai.chat_settings WHERE singleton AND pay_enabled AND enabled AND pro_limit>0;
 IF price IS NULL OR ai.chat_pro_active(p_session) THEN RAISE EXCEPTION 'offer not available'; END IF;
 SELECT o.id INTO order_id FROM commercial.orders o WHERE o.account_id=account AND o.product='ai_pro' AND o.state IN ('new','pending','review');
 IF FOUND THEN RETURN order_id; END IF;
 IF (SELECT count(*) FROM commercial.orders WHERE product='ai_pro' AND state IN ('new','pending','review'))>=500 OR (SELECT count(*) FROM commercial.orders WHERE account_id=account AND created_at>clock_timestamp()-interval '1 day')>=3 THEN RAISE EXCEPTION 'order capacity'; END IF;
 order_id:=gen_random_uuid();
 INSERT INTO commercial.orders(id,account_id,product,monthly_limit,amount_minor) VALUES(order_id,account,'ai_pro',1,price);
 RETURN order_id;
END $$;
REVOKE ALL ON FUNCTION ai.chat_pro_active(bytea),ai.chat_pro_latest(bytea),ai.chat_create_pro(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ai.chat_pro_active(bytea),ai.chat_pro_latest(bytea),ai.chat_create_pro(bytea) TO oly_chat;
-- Keep the existing commercial project payment logic unchanged.
ALTER FUNCTION commercial.record_payment(uuid,text,text,text,integer) RENAME TO record_project_payment;
REVOKE ALL ON FUNCTION commercial.record_project_payment(uuid,text,text,text,integer) FROM PUBLIC;
CREATE FUNCTION commercial.record_payment(p_id uuid,p_provider text,p_status text,p_url text,p_refunded integer) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o commercial.orders%ROWTYPE; target text; expiry timestamptz;
BEGIN
 SELECT * INTO o FROM commercial.orders WHERE id=p_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown order'; END IF;
 IF o.product<>'ai_pro' THEN PERFORM commercial.record_project_payment(p_id,p_provider,p_status,p_url,p_refunded);RETURN; END IF;
 IF p_status IS NULL OR p_status NOT IN ('pending','succeeded','canceled','review') OR p_url IS NULL OR octet_length(p_url)>2048 OR p_refunded IS NULL OR p_refunded<o.refunded_minor OR p_refunded>o.amount_minor OR (p_status<>'review' AND (p_provider IS NULL OR p_provider !~ '^[a-f0-9-]{36}$')) OR (o.provider_id IS NOT NULL AND o.provider_id IS DISTINCT FROM p_provider) THEN RAISE EXCEPTION 'payment mismatch'; END IF;
 IF o.state='canceled' OR o.state='refunded' AND p_refunded=o.refunded_minor THEN RETURN; END IF;
 target:=o.state;expiry:=o.activated_until;
 IF p_status='review' THEN IF o.state<>'paid' THEN target:='review'; END IF;
 ELSIF p_refunded>0 THEN target:='refunded';
 ELSIF p_status='succeeded' THEN IF o.state<>'paid' THEN expiry:=clock_timestamp()+interval '30 days';target:='paid'; END IF;
 ELSIF o.state<>'paid' THEN target:=CASE WHEN p_status='canceled' THEN 'canceled' ELSE 'pending' END; END IF;
 UPDATE commercial.orders SET provider_id=coalesce(o.provider_id,p_provider),state=target,checkout_url=CASE WHEN target='pending' THEN p_url ELSE '' END,refunded_minor=p_refunded,activated_until=expiry,due_at=clock_timestamp()+CASE WHEN target='paid' THEN interval '12 hours' ELSE interval '1 minute' END WHERE id=o.id;
 IF target<>o.state OR p_refunded<>o.refunded_minor THEN INSERT INTO commercial.payment_audit(order_id,state,refunded_minor) VALUES(o.id,target,p_refunded); END IF;
END $$;
REVOKE ALL ON FUNCTION commercial.record_payment(uuid,text,text,text,integer) FROM PUBLIC;
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_billing') THEN
 GRANT EXECUTE ON FUNCTION commercial.record_payment(uuid,text,text,text,integer) TO oly_billing;
END IF; END $$;
COMMIT;
