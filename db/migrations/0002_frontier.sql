-- S3: durable bounded frontier. Apply with migration role, not crawler.
BEGIN;
CREATE SCHEMA crawl;
REVOKE ALL ON SCHEMA crawl FROM PUBLIC;
CREATE TABLE crawl.origins (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 origin text NOT NULL UNIQUE CHECK(length(origin) BETWEEN 8 AND 512),
 allowed boolean NOT NULL DEFAULT false,
 next_allowed_at timestamptz NOT NULL DEFAULT now(),
 active_until timestamptz,
 generation bigint NOT NULL DEFAULT 0,
 policy_version bigint NOT NULL DEFAULT 1
);
CREATE TABLE crawl.jobs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 url text NOT NULL CHECK(octet_length(url) BETWEEN 8 AND 4096),
 url_hash bytea NOT NULL CHECK(octet_length(url_hash)=32),
 priority smallint NOT NULL CHECK(priority BETWEEN 0 AND 1000),
 due_at timestamptz NOT NULL DEFAULT now(),
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','leased','done','failed')),
 generation bigint NOT NULL DEFAULT 0,
 lease_token uuid,
 lease_until timestamptz,
 policy_version bigint,
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 5),
 UNIQUE(origin_id,url_hash),
 CHECK((state='leased')=(lease_token IS NOT NULL AND lease_until IS NOT NULL))
);
CREATE INDEX jobs_ready ON crawl.jobs(origin_id,priority DESC,due_at,id) WHERE state='queued';
CREATE INDEX jobs_expired ON crawl.jobs(lease_until) WHERE state='leased';
CREATE INDEX origins_ready ON crawl.origins(next_allowed_at,id) WHERE allowed;
-- Admission must serialize through this row; counts include leased jobs.
CREATE TABLE crawl.capacity (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 max_pending integer NOT NULL DEFAULT 250000 CHECK(max_pending BETWEEN 1 AND 250000),
 max_per_origin integer NOT NULL DEFAULT 2000 CHECK(max_per_origin BETWEEN 1 AND 2000)
);
INSERT INTO crawl.capacity DEFAULT VALUES;
COMMIT;
