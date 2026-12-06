BEGIN;
ALTER TABLE crawl.origins ADD COLUMN http_next_at timestamptz NOT NULL DEFAULT '-infinity';
CREATE TABLE crawl.http_budget(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 budget_day date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 reserved_count integer NOT NULL DEFAULT 0 CHECK(reserved_count>=0),
 daily_limit integer NOT NULL DEFAULT 5000 CHECK(daily_limit BETWEEN 1 AND 40000),
 next_at timestamptz NOT NULL DEFAULT '-infinity'
);
INSERT INTO crawl.http_budget DEFAULT VALUES;
COMMIT;
