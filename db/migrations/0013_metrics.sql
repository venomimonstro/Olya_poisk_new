BEGIN;
CREATE SCHEMA analytics;
REVOKE ALL ON SCHEMA analytics FROM PUBLIC;
CREATE TABLE analytics.counters(
 id text PRIMARY KEY CHECK(id~'^[a-f0-9]{32}$'),
 property_id uuid NOT NULL,
 project_id uuid NOT NULL,
 active boolean NOT NULL DEFAULT false,
 daily_limit integer NOT NULL DEFAULT 5000 CHECK(daily_limit BETWEEN 1 AND 5000),
 budget_day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 used integer NOT NULL DEFAULT 0 CHECK(used>=0),
 FOREIGN KEY(property_id,project_id) REFERENCES workspace.properties(id,project_id)
);
CREATE TABLE analytics.keys(
 counter_id text NOT NULL REFERENCES analytics.counters(id),
 kind text NOT NULL CHECK(kind IN ('pageview','goal')),
 key text NOT NULL CHECK(key~'^[a-z][a-z0-9_-]{0,47}$'),
 active boolean NOT NULL DEFAULT false,
 PRIMARY KEY(counter_id,kind,key)
);
CREATE TABLE analytics.budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 used integer NOT NULL DEFAULT 0 CHECK(used>=0),
 daily_limit integer NOT NULL DEFAULT 50000 CHECK(daily_limit BETWEEN 1 AND 50000)
);
INSERT INTO analytics.budget DEFAULT VALUES;
-- Only event IDs and registered keys, no URL, referrer, IP or session fingerprint.
CREATE TABLE analytics.events(
 counter_id text NOT NULL,
 event_id text NOT NULL CHECK(event_id~'^[a-f0-9]{32}$'),
 kind text NOT NULL,
 key text NOT NULL,
 received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(counter_id,event_id),
 FOREIGN KEY(counter_id,kind,key) REFERENCES analytics.keys(counter_id,kind,key)
);
CREATE INDEX events_retention ON analytics.events(received_at);
CREATE TABLE analytics.daily(
 counter_id text NOT NULL,
 day date NOT NULL,
 kind text NOT NULL,
 key text NOT NULL,
 events bigint NOT NULL CHECK(events>0),
 PRIMARY KEY(counter_id,day,kind,key),
 FOREIGN KEY(counter_id,kind,key) REFERENCES analytics.keys(counter_id,kind,key)
);
CREATE INDEX daily_retention ON analytics.daily(day);
-- No PUBLIC or runtime grants: collector authorization and tenant report
-- access must be explicitly provisioned and tested separately.
COMMIT;
