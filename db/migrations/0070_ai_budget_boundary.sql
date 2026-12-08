BEGIN;
-- Keep budget state writes in one narrow audited interface. A compromised
-- runtime cannot reset spend counters, change ledger rows, or read history.
GRANT INSERT(id,budget_month,reserved_amount,state) ON ai.requests TO oly_ai_gate;

CREATE FUNCTION ai.reserve_request(p_id text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE; current_month date;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid reservation'; END IF;
 SELECT * INTO STRICT b FROM ai.budget WHERE singleton FOR UPDATE;
 current_month:=date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC')::date;
 IF NOT b.enabled OR b.paused OR current_month<b.budget_month THEN RETURN 0; END IF;
 IF current_month>b.budget_month THEN
  IF b.inflight<>0 OR b.reserved<>0 THEN RETURN 0; END IF;
  b.spent:=0;
 END IF;
 IF b.inflight>=2 OR b.spent>b.monthly_cap OR b.reserved>b.monthly_cap-b.spent
    OR b.per_request_cap>b.monthly_cap-b.spent-b.reserved THEN RETURN 0; END IF;
 INSERT INTO ai.requests(id,budget_month,reserved_amount,state)
 VALUES(p_id,current_month,b.per_request_cap,'reserved');
 UPDATE ai.budget SET budget_month=current_month,spent=b.spent,
 reserved=b.reserved+b.per_request_cap,inflight=b.inflight+1 WHERE singleton;
 RETURN b.per_request_cap;
END $$;
REVOKE ALL ON FUNCTION ai.reserve_request(text) FROM PUBLIC;
ALTER FUNCTION ai.reserve_request(text) OWNER TO oly_ai_gate;

CREATE FUNCTION ai.finish_request(p_id text,p_maximum bigint,p_cost bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE; r ai.requests%ROWTYPE;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' OR p_maximum IS NULL OR p_maximum NOT BETWEEN 1 AND 1000000000000
 OR p_cost IS NOT NULL AND p_cost NOT BETWEEN 0 AND 1000000000000
 THEN RAISE EXCEPTION 'invalid settlement'; END IF;
 SELECT * INTO STRICT b FROM ai.budget WHERE singleton FOR UPDATE;
 SELECT * INTO STRICT r FROM ai.requests WHERE id=p_id FOR UPDATE;
 IF r.budget_month<>b.budget_month OR r.reserved_amount<>p_maximum THEN RAISE EXCEPTION 'reservation mismatch'; END IF;
 IF r.state='settled' AND p_cost IS NOT NULL AND r.actual_amount=p_cost THEN RETURN; END IF;
 IF r.state='unknown' AND p_cost IS NULL THEN RETURN; END IF;
 IF r.state<>'reserved' OR b.inflight<1 OR b.reserved<r.reserved_amount THEN RAISE EXCEPTION 'reservation not eligible'; END IF;
 IF p_cost IS NULL THEN
  UPDATE ai.requests SET state='unknown',finished_at=clock_timestamp() WHERE id=p_id;
  UPDATE ai.budget SET paused=true,inflight=b.inflight-1 WHERE singleton;
 ELSE
  UPDATE ai.requests SET state='settled',actual_amount=p_cost,finished_at=clock_timestamp() WHERE id=p_id;
  UPDATE ai.budget SET spent=b.spent+p_cost,reserved=b.reserved-r.reserved_amount,inflight=b.inflight-1,
  paused=b.paused OR p_cost>r.reserved_amount OR b.spent+p_cost+b.reserved-r.reserved_amount>b.monthly_cap WHERE singleton;
 END IF;
END $$;
REVOKE ALL ON FUNCTION ai.finish_request(text,bigint,bigint) FROM PUBLIC;
ALTER FUNCTION ai.finish_request(text,bigint,bigint) OWNER TO oly_ai_gate;

-- Upgrade existing role; fresh bootstrap creates this role after migrations.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='oly_ai_runtime') THEN
  REVOKE ALL ON ai.budget,ai.requests FROM oly_ai_runtime;
  REVOKE UPDATE(budget_month,spent,reserved,inflight,paused) ON ai.budget FROM oly_ai_runtime;
  REVOKE INSERT(id,budget_month,reserved_amount,state),UPDATE(state,actual_amount,finished_at) ON ai.requests FROM oly_ai_runtime;
  GRANT EXECUTE ON FUNCTION ai.reserve_request(text),ai.finish_request(text,bigint,bigint) TO oly_ai_runtime;
 END IF;
END $$;
COMMIT;
