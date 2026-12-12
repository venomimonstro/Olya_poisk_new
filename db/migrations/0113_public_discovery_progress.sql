BEGIN;
-- Expose only non-sensitive aggregate counts, not revenue, spend or traffic.
CREATE VIEW project.public_index_growth AS
 SELECT (stats->>'candidates')::bigint AS candidates,(stats->>'published_sites')::bigint AS published_sites,sampled_at
 FROM project.index_daily ORDER BY day DESC LIMIT 1;
REVOKE ALL ON project.public_index_growth FROM PUBLIC;
GRANT SELECT ON project.public_index_growth TO oly_search;
COMMIT;
