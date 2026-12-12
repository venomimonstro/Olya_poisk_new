BEGIN;
CREATE TABLE project.discovery_snapshot (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 candidates bigint NOT NULL CHECK(candidates>=0),
 published_sites bigint NOT NULL CHECK(published_sites>=0),
 sampled_at timestamptz NOT NULL
);
REVOKE ALL ON project.discovery_snapshot FROM PUBLIC;
CREATE FUNCTION project.refresh_discovery_snapshot() RETURNS void
LANGUAGE sql SET search_path=pg_catalog AS $$
 INSERT INTO project.discovery_snapshot(singleton,candidates,published_sites,sampled_at)
 SELECT true,(SELECT count(*) FROM crawl.discovery_pool),
 (SELECT count(DISTINCT d.origin_id) FROM corpus.documents d
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version),
 clock_timestamp()
 ON CONFLICT(singleton) DO UPDATE SET candidates=excluded.candidates,published_sites=excluded.published_sites,sampled_at=excluded.sampled_at
$$;
REVOKE ALL ON FUNCTION project.refresh_discovery_snapshot() FROM PUBLIC;
CREATE OR REPLACE VIEW project.public_index_growth AS
 SELECT candidates,published_sites,sampled_at FROM project.discovery_snapshot
 UNION ALL
 SELECT (stats->>'candidates')::bigint,(stats->>'published_sites')::bigint,sampled_at
 FROM (SELECT stats,sampled_at FROM project.index_daily ORDER BY day DESC LIMIT 1) p
 WHERE NOT EXISTS(SELECT 1 FROM project.discovery_snapshot WHERE singleton);
REVOKE ALL ON project.public_index_growth FROM PUBLIC;
GRANT SELECT ON project.public_index_growth TO oly_search;
COMMIT;
