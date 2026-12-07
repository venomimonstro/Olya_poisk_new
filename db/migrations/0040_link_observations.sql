BEGIN;
-- One bounded observation per document; no history of external URLs.
CREATE TABLE corpus.link_observations (
 document_id bigint PRIMARY KEY,
 revision_id bigint NOT NULL,
 target_origins jsonb NOT NULL CHECK(jsonb_typeof(target_origins)='array' AND jsonb_array_length(target_origins)<=16 AND octet_length(target_origins::text)<=8192),
 observed_at timestamptz NOT NULL,
 FOREIGN KEY(document_id,revision_id) REFERENCES corpus.revisions(document_id,id) ON DELETE CASCADE
);
-- A link is an observation, not an admission or a publication grant.
-- Keep source policy and latest/publication pointers in the read predicate.
CREATE VIEW corpus.current_link_evidence WITH (security_barrier=true) AS
 SELECT src.id AS from_origin_id,d.id AS document_id,dst.id AS to_origin_id
 FROM corpus.link_observations l
 JOIN corpus.documents d ON d.id=l.document_id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=l.revision_id
 JOIN crawl.origins src ON src.id=d.origin_id
 CROSS JOIN LATERAL jsonb_array_elements_text(l.target_origins) AS target(origin)
 JOIN crawl.origins dst ON dst.origin=target.origin
 WHERE d.allowed AND NOT d.crawl_hidden
 AND d.latest_revision_id=r.id AND d.published_revision_id=r.id
 AND src.allowed AND src.index_approved AND dst.allowed AND dst.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=src.policy_version
 AND src.id<>dst.id
 AND l.observed_at>current_timestamp-interval '30 days' AND l.observed_at<=current_timestamp;
REVOKE ALL ON corpus.link_observations,corpus.current_link_evidence FROM PUBLIC;
-- New observations require full HTML; old validators cannot bootstrap graph evidence.
UPDATE crawl.jobs SET etag_v1='',etag_revision_id=NULL,etag_full_at=NULL WHERE etag_v1<>'';
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT SELECT,INSERT,UPDATE ON corpus.link_observations TO oly_crawl';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_worker') THEN
  EXECUTE 'GRANT SELECT ON corpus.current_link_evidence TO oly_worker';
 END IF;
END $$;
COMMIT;
