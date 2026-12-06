BEGIN;
CREATE ROLE oly_seed NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA crawl TO oly_seed;
GRANT SELECT ON crawl.origins,crawl.jobs,crawl.capacity TO oly_seed;
GRANT UPDATE(singleton) ON crawl.capacity TO oly_seed;
-- Row-lock privilege only; trusted operator role, not an external API.
GRANT UPDATE(http_next_at) ON crawl.origins TO oly_seed;
GRANT INSERT(origin_id,url,url_hash,priority,due_at) ON crawl.jobs TO oly_seed;
GRANT USAGE ON SEQUENCE crawl.jobs_id_seq TO oly_seed;
COMMIT;
