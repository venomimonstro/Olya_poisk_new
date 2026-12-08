BEGIN;
CREATE ROLE oly_rank_writer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus TO oly_rank_writer;
GRANT EXECUTE ON FUNCTION corpus.save_siterank(bigint,timestamptz,text,jsonb),corpus.collect_coverage(integer) TO oly_rank_writer;
COMMIT;
