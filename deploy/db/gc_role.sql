BEGIN;
CREATE ROLE oly_index_gc NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA corpus TO oly_index_gc;
GRANT EXECUTE ON FUNCTION corpus.gc_candidates(bigint,integer),corpus.gc_revision(bigint) TO oly_index_gc;
GRANT SELECT ON corpus.gc_audit TO oly_index_gc;
-- No direct writes or membership in gate.
GRANT EXECUTE ON FUNCTION corpus.storage_relations(),corpus.storage_counts(),corpus.scrub_contents(bytea,integer) TO oly_index_gc;
COMMIT;
