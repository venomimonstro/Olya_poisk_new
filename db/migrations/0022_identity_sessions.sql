BEGIN;
CREATE TABLE identity.login_budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 used integer NOT NULL DEFAULT 0 CHECK(used>=0),
 daily_limit integer NOT NULL DEFAULT 300 CHECK(daily_limit BETWEEN 1 AND 10000)
);
INSERT INTO identity.login_budget DEFAULT VALUES;
CREATE TABLE identity.login_addresses(
 email text PRIMARY KEY CHECK(email=lower(email) AND length(email) BETWEEN 8 AND 254),
 last_issued_at timestamptz NOT NULL,
 budget_day date NOT NULL,
 issued integer NOT NULL CHECK(issued BETWEEN 1 AND 5)
);
CREATE TABLE identity.login_challenges(
 id text PRIMARY KEY CHECK(id~'^[a-f0-9]{32}$'),
 email text NOT NULL REFERENCES identity.login_addresses(email),
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 expires_at timestamptz NOT NULL,
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 5),
 consumed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX login_challenges_email ON identity.login_challenges(email,created_at);
CREATE INDEX login_challenges_expiry ON identity.login_challenges(expires_at);
CREATE TABLE identity.sessions(
 digest bytea PRIMARY KEY CHECK(octet_length(digest)=32),
 account_id uuid NOT NULL REFERENCES identity.accounts(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 last_seen_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz
);
CREATE INDEX sessions_account ON identity.sessions(account_id,created_at);
CREATE INDEX sessions_expiry ON identity.sessions(expires_at);
REVOKE ALL ON identity.login_budget,identity.login_addresses,identity.login_challenges,identity.sessions FROM PUBLIC;
COMMIT;
