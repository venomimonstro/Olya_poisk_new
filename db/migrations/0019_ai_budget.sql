BEGIN;
CREATE SCHEMA ai;
REVOKE ALL ON SCHEMA ai FROM PUBLIC;
-- Currency is integer micro-rubles, never floating point.
CREATE TABLE ai.budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_month date NOT NULL DEFAULT date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC')::date,
 monthly_cap bigint NOT NULL DEFAULT 500000000 CHECK(monthly_cap BETWEEN 1 AND 1000000000000),
 per_request_cap bigint NOT NULL DEFAULT 5000000 CHECK(per_request_cap BETWEEN 1 AND monthly_cap),
 spent bigint NOT NULL DEFAULT 0 CHECK(spent>=0),
 reserved bigint NOT NULL DEFAULT 0 CHECK(reserved>=0),
 inflight integer NOT NULL DEFAULT 0 CHECK(inflight BETWEEN 0 AND 2),
 enabled boolean NOT NULL DEFAULT false,
 paused boolean NOT NULL DEFAULT false
);
INSERT INTO ai.budget DEFAULT VALUES;
CREATE TABLE ai.requests(
 id text PRIMARY KEY CHECK(id~'^[a-f0-9]{32}$'),
 budget_month date NOT NULL,
 reserved_amount bigint NOT NULL CHECK(reserved_amount>0),
 actual_amount bigint CHECK(actual_amount>=0),
 state text NOT NULL CHECK(state IN ('reserved','settled','unknown')),
 created_at timestamptz NOT NULL DEFAULT now(),
 finished_at timestamptz,
 CHECK((state='settled')=(actual_amount IS NOT NULL))
);
CREATE INDEX ai_requests_state ON ai.requests(state,created_at);
COMMIT;
