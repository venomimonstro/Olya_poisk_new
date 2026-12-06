BEGIN;
CREATE SCHEMA commercial;
REVOKE ALL ON SCHEMA commercial FROM PUBLIC;
CREATE TABLE commercial.entitlements(
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 product text NOT NULL CHECK(product IN ('site_search','business_search')),
 active_until timestamptz NOT NULL,
 revoked_at timestamptz,
 monthly_limit integer NOT NULL CHECK(monthly_limit BETWEEN 1 AND 50000),
 budget_month date NOT NULL DEFAULT date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC')::date,
 used integer NOT NULL DEFAULT 0 CHECK(used>=0),
 grant_reference text NOT NULL CHECK(octet_length(grant_reference) BETWEEN 1 AND 512),
 PRIMARY KEY(project_id,product)
);
CREATE TABLE commercial.api_keys(
 id text PRIMARY KEY CHECK(id~'^[a-f0-9]{16}$'),
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 project_id uuid NOT NULL,
 product text NOT NULL,
 property_id uuid,
 origin text,
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(project_id,product) REFERENCES commercial.entitlements(project_id,product),
 FOREIGN KEY(property_id,project_id) REFERENCES workspace.properties(id,project_id),
 CHECK((product='site_search' AND property_id IS NOT NULL AND origin IS NOT NULL) OR
       (product='business_search' AND property_id IS NULL AND origin IS NULL)),
 CHECK(origin IS NULL OR octet_length(origin) BETWEEN 9 AND 512)
);
CREATE TABLE commercial.api_budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 used integer NOT NULL DEFAULT 0 CHECK(used>=0),
 daily_limit integer NOT NULL DEFAULT 10000 CHECK(daily_limit BETWEEN 1 AND 100000)
);
INSERT INTO commercial.api_budget DEFAULT VALUES;
COMMIT;
