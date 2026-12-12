BEGIN;
-- Preserve all existing amounts, manual pauses, and provider limits.
-- Shared by conversational AI and the workspace AI runtime.
CREATE OR REPLACE FUNCTION ai.reserve_request(p_id text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE; current_month date; stale_count integer; uncertain_count bigint; uncertain_amount bigint;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' THEN RAISE EXCEPTION 'invalid reservation'; END IF;
 SELECT * INTO STRICT b FROM ai.budget WHERE singleton FOR UPDATE;
 current_month:=date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC')::date;
 -- A crashed runtime can leave the shared two-slot gate occupied forever.
 -- Both supported runtimes bound provider IO well below ten minutes.
 -- Convert stale reservations to unknown, never refund their cost.
 WITH stale AS (
  UPDATE ai.requests SET state='unknown',finished_at=clock_timestamp()
  WHERE budget_month=b.budget_month AND state='reserved'
    AND created_at<clock_timestamp()-interval '10 minutes'
  RETURNING id
 ) SELECT count(*)::integer INTO stale_count FROM stale;
 IF stale_count>b.inflight THEN RAISE EXCEPTION 'inconsistent active ledger'; END IF;
 IF stale_count>0 THEN
  b.inflight:=b.inflight-stale_count;
  UPDATE ai.budget SET inflight=b.inflight WHERE singleton;
 END IF;
 SELECT count(*),coalesce(sum(reserved_amount),0)::bigint INTO uncertain_count,uncertain_amount
 FROM ai.requests WHERE budget_month=b.budget_month AND state='unknown';
 IF uncertain_count>=3 OR uncertain_amount>b.monthly_cap/10 THEN
  b.paused:=true;
  UPDATE ai.budget SET paused=true WHERE singleton;
 END IF;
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

CREATE OR REPLACE FUNCTION ai.finish_request(p_id text,p_maximum bigint,p_cost bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE; r ai.requests%ROWTYPE; uncertain_count bigint; uncertain_amount bigint;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' OR p_maximum IS NULL OR p_maximum NOT BETWEEN 1 AND 1000000000000
 OR p_cost IS NOT NULL AND p_cost NOT BETWEEN 0 AND 1000000000000
 THEN RAISE EXCEPTION 'invalid settlement'; END IF;
 SELECT * INTO STRICT b FROM ai.budget WHERE singleton FOR UPDATE;
 SELECT * INTO STRICT r FROM ai.requests WHERE id=p_id FOR UPDATE;
 IF r.budget_month<>b.budget_month OR r.reserved_amount<>p_maximum THEN RAISE EXCEPTION 'reservation mismatch'; END IF;
 IF r.state='settled' AND p_cost IS NOT NULL AND r.actual_amount=p_cost THEN RETURN; END IF;
 IF r.state='unknown' AND p_cost IS NULL THEN RETURN; END IF;
 IF r.state NOT IN ('reserved','unknown') OR (r.state='reserved' AND b.inflight<1) OR b.reserved<r.reserved_amount THEN RAISE EXCEPTION 'reservation not eligible'; END IF;
 IF p_cost IS NULL THEN
  UPDATE ai.requests SET state='unknown',finished_at=clock_timestamp() WHERE id=p_id;
  SELECT count(*),coalesce(sum(reserved_amount),0)::bigint INTO uncertain_count,uncertain_amount
  FROM ai.requests WHERE budget_month=b.budget_month AND state='unknown';
  -- Uncertain charges continue to occupy budget, not active provider slots.
  -- A small number is tolerated, but no automatic zero-cost reconciliation.
  UPDATE ai.budget SET paused=b.paused OR uncertain_count>=3 OR uncertain_amount>b.monthly_cap/10,
    inflight=b.inflight-1 WHERE singleton;
 ELSE
  -- A late verified cost may settle a reservation already marked unknown.
  UPDATE ai.requests SET state='settled',actual_amount=p_cost,finished_at=clock_timestamp() WHERE id=p_id;
  UPDATE ai.budget SET spent=b.spent+p_cost,reserved=b.reserved-r.reserved_amount,
    inflight=b.inflight-CASE WHEN r.state='reserved' THEN 1 ELSE 0 END,
    paused=b.paused OR p_cost>r.reserved_amount OR b.spent+p_cost+b.reserved-r.reserved_amount>b.monthly_cap WHERE singleton;
 END IF;
END $$;
REVOKE ALL ON FUNCTION ai.finish_request(text,bigint,bigint) FROM PUBLIC;
ALTER FUNCTION ai.finish_request(text,bigint,bigint) OWNER TO oly_ai_gate;

COMMIT;
