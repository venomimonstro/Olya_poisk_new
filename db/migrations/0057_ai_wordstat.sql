BEGIN;
-- Separate account quota; no question text or source text in the AI ledger.
CREATE ROLE oly_ai_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA identity,ai TO oly_ai_gate;
GRANT SELECT(id,verified_at,disabled_at),UPDATE(verified_at) ON identity.accounts TO oly_ai_gate;
GRANT SELECT(digest,account_id,expires_at,last_seen_at,revoked_at),UPDATE(last_seen_at) ON identity.sessions TO oly_ai_gate;
CREATE TABLE ai.user_daily(
 account_id uuid PRIMARY KEY REFERENCES identity.accounts(id),
 day date NOT NULL,
 used integer NOT NULL CHECK(used BETWEEN 1 AND 5)
);
GRANT SELECT,INSERT,UPDATE(day,used) ON ai.user_daily TO oly_ai_gate;
CREATE FUNCTION ai.check_user(p_session bytea,p_charge boolean) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE actor uuid; today date;
BEGIN
 IF octet_length(p_session) IS DISTINCT FROM 32 OR p_charge IS NULL THEN RETURN false; END IF;
 SELECT a.id INTO actor FROM identity.sessions s JOIN identity.accounts a ON a.id=s.account_id
 WHERE s.digest=p_session AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
 AND s.last_seen_at>clock_timestamp()-interval '2 hours' AND a.verified_at IS NOT NULL AND a.disabled_at IS NULL FOR SHARE OF s,a;
 IF actor IS NULL THEN RETURN false; END IF;
 IF NOT p_charge THEN RETURN true; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 INSERT INTO ai.user_daily(account_id,day,used) VALUES(actor,today,1)
 ON CONFLICT(account_id) DO UPDATE SET day=excluded.day,used=CASE WHEN ai.user_daily.day<excluded.day THEN 1 ELSE ai.user_daily.used+1 END
 WHERE ai.user_daily.day<excluded.day OR (ai.user_daily.day=excluded.day AND ai.user_daily.used<5);
 RETURN FOUND;
END $$;
REVOKE ALL ON FUNCTION ai.check_user(bytea,boolean) FROM PUBLIC;
ALTER FUNCTION ai.check_user(bytea,boolean) OWNER TO oly_ai_gate;
-- Operator reconciliation never releases ambiguous reservations implicitly.
CREATE TABLE ai.reconciliation(
 request_id text PRIMARY KEY REFERENCES ai.requests(id),
 cost_micro bigint NOT NULL CHECK(cost_micro BETWEEN 0 AND 1000000000000),
 evidence text NOT NULL CHECK(octet_length(evidence) BETWEEN 1 AND 512),
 actor text NOT NULL,
 reconciled_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON ai.reconciliation FROM PUBLIC;
GRANT SELECT,UPDATE ON ai.budget,ai.requests TO oly_ai_gate;
GRANT INSERT ON ai.reconciliation TO oly_ai_gate;
CREATE FUNCTION ai.reconcile(p_id text,p_cost bigint,p_evidence text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE; r ai.requests%ROWTYPE;
BEGIN
 IF p_id IS NULL OR p_id !~ '^[a-f0-9]{32}$' OR p_cost IS NULL OR p_cost NOT BETWEEN 0 AND 1000000000000 OR p_evidence IS NULL OR octet_length(btrim(p_evidence)) NOT BETWEEN 1 AND 512 THEN RAISE EXCEPTION 'invalid reconciliation'; END IF;
 SELECT * INTO b FROM ai.budget WHERE singleton FOR UPDATE;
 IF b.enabled THEN RAISE EXCEPTION 'disable provider budget and stop runtime before reconciliation'; END IF;
 SELECT * INTO r FROM ai.requests WHERE id=p_id FOR UPDATE;
 IF NOT FOUND OR r.state NOT IN ('reserved','unknown') OR r.budget_month<>b.budget_month OR b.reserved<r.reserved_amount OR r.state='reserved' AND (r.created_at>clock_timestamp()-interval '10 minutes' OR b.inflight<1) THEN RAISE EXCEPTION 'reservation not eligible'; END IF;
 UPDATE ai.requests SET state='settled',actual_amount=p_cost,finished_at=clock_timestamp() WHERE id=p_id;
 UPDATE ai.budget SET spent=spent+p_cost,reserved=reserved-r.reserved_amount,inflight=inflight-CASE WHEN r.state='reserved' THEN 1 ELSE 0 END,paused=true WHERE singleton;
 INSERT INTO ai.reconciliation(request_id,cost_micro,evidence,actor) VALUES(p_id,p_cost,btrim(p_evidence),session_user);
END $$;
REVOKE ALL ON FUNCTION ai.reconcile(text,bigint,text) FROM PUBLIC;
ALTER FUNCTION ai.reconcile(text,bigint,text) OWNER TO oly_ai_gate;
CREATE FUNCTION ai.configure(p_enabled boolean,p_cap bigint,p_per bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE b ai.budget%ROWTYPE;
BEGIN
 IF p_enabled IS NULL OR p_cap IS NULL OR p_cap NOT BETWEEN 1 AND 1000000000000 OR p_per IS NULL OR p_per NOT BETWEEN 1 AND p_cap THEN RAISE EXCEPTION 'invalid budget'; END IF;
 SELECT * INTO b FROM ai.budget WHERE singleton FOR UPDATE;
 IF p_enabled AND (b.reserved<>0 OR b.inflight<>0 OR b.spent>p_cap OR EXISTS(SELECT 1 FROM ai.requests WHERE state IN ('reserved','unknown'))) THEN RAISE EXCEPTION 'unresolved budget'; END IF;
 UPDATE ai.budget SET enabled=p_enabled,monthly_cap=p_cap,per_request_cap=p_per,paused=CASE WHEN p_enabled THEN false ELSE paused END WHERE singleton;
END $$;
REVOKE ALL ON FUNCTION ai.configure(boolean,bigint,bigint) FROM PUBLIC;
ALTER FUNCTION ai.configure(boolean,bigint,bigint) OWNER TO oly_ai_gate;

-- Wordstat counts only explicitly reviewed public phrases, never arbitrary
-- search logs, raw IPs, account IDs, cookies or query history.
CREATE SCHEMA wordstat;
REVOKE ALL ON SCHEMA wordstat FROM PUBLIC;
CREATE TABLE wordstat.phrases(
 phrase text PRIMARY KEY CHECK(octet_length(phrase) BETWEEN 2 AND 128),
 enabled boolean NOT NULL DEFAULT true
);
CREATE TABLE wordstat.daily(
 phrase text NOT NULL REFERENCES wordstat.phrases(phrase),
 day date NOT NULL,
 requests integer NOT NULL CHECK(requests BETWEEN 1 AND 100000),
 PRIMARY KEY(phrase,day)
);
CREATE INDEX wordstat_day ON wordstat.daily(day);
CREATE TABLE wordstat.budget(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,used integer NOT NULL DEFAULT 0 CHECK(used BETWEEN 0 AND 100000));
INSERT INTO wordstat.budget DEFAULT VALUES;
CREATE ROLE oly_wordstat_gate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA wordstat TO oly_wordstat_gate;
GRANT SELECT,INSERT,UPDATE(enabled) ON wordstat.phrases TO oly_wordstat_gate;
GRANT SELECT,INSERT,UPDATE(requests),DELETE ON wordstat.daily TO oly_wordstat_gate;
GRANT SELECT,UPDATE(day,used) ON wordstat.budget TO oly_wordstat_gate;
CREATE FUNCTION wordstat.observe(p_phrase text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE today date;
BEGIN
 IF p_phrase IS NULL OR octet_length(p_phrase)>128 OR NOT EXISTS(SELECT 1 FROM wordstat.phrases p WHERE p.phrase=p_phrase AND p.enabled) THEN RETURN; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 UPDATE wordstat.budget SET day=today,used=CASE WHEN day<today THEN 1 ELSE used+1 END
 WHERE singleton AND (day<today OR day=today AND used<100000);
 IF NOT FOUND THEN RETURN; END IF;
 INSERT INTO wordstat.daily(phrase,day,requests) VALUES(p_phrase,today,1)
 ON CONFLICT(phrase,day) DO UPDATE SET requests=wordstat.daily.requests+1 WHERE wordstat.daily.requests<100000;
END $$;
REVOKE ALL ON FUNCTION wordstat.observe(text) FROM PUBLIC;
ALTER FUNCTION wordstat.observe(text) OWNER TO oly_wordstat_gate;
CREATE FUNCTION wordstat.report(p_prefix text,p_days integer)
RETURNS TABLE(phrase text,requests bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE today date;
BEGIN
 IF p_prefix IS NULL OR octet_length(p_prefix) NOT BETWEEN 2 AND 128 OR p_days IS NULL OR p_days NOT IN (7,30,90) THEN RAISE EXCEPTION 'invalid report'; END IF;
 today:=(clock_timestamp() AT TIME ZONE 'UTC')::date;
 RETURN QUERY SELECT p.phrase,sum(d.requests)::bigint FROM wordstat.phrases p JOIN wordstat.daily d ON d.phrase=p.phrase
 WHERE p.enabled AND left(p.phrase,length(p_prefix))=p_prefix AND d.day BETWEEN today-p_days AND today-1
 GROUP BY p.phrase HAVING sum(d.requests)>=20 ORDER BY sum(d.requests) DESC,p.phrase LIMIT 50;
END $$;
REVOKE ALL ON FUNCTION wordstat.report(text,integer) FROM PUBLIC;
ALTER FUNCTION wordstat.report(text,integer) OWNER TO oly_wordstat_gate;
CREATE FUNCTION wordstat.set_phrase(p_phrase text,p_enabled boolean) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_phrase IS NULL OR octet_length(p_phrase) NOT BETWEEN 2 AND 128 OR p_enabled IS NULL THEN RAISE EXCEPTION 'invalid phrase'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,57);
 IF NOT EXISTS(SELECT 1 FROM wordstat.phrases WHERE phrase=p_phrase) AND (SELECT count(*) FROM wordstat.phrases)>=10000 THEN RAISE EXCEPTION 'vocabulary capacity'; END IF;
 INSERT INTO wordstat.phrases(phrase,enabled) VALUES(p_phrase,p_enabled) ON CONFLICT(phrase) DO UPDATE SET enabled=excluded.enabled;
END $$;
REVOKE ALL ON FUNCTION wordstat.set_phrase(text,boolean) FROM PUBLIC;
ALTER FUNCTION wordstat.set_phrase(text,boolean) OWNER TO oly_wordstat_gate;
CREATE FUNCTION wordstat.prune() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n bigint;
BEGIN
 DELETE FROM wordstat.daily d USING (SELECT phrase,day FROM wordstat.daily WHERE day<(clock_timestamp() AT TIME ZONE 'UTC')::date-90 ORDER BY day,phrase LIMIT 5000) x WHERE d.phrase=x.phrase AND d.day=x.day;
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;
REVOKE ALL ON FUNCTION wordstat.prune() FROM PUBLIC;
ALTER FUNCTION wordstat.prune() OWNER TO oly_wordstat_gate;
COMMIT;
