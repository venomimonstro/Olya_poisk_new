BEGIN;
-- Count current published full-fetch observations, including pages without
-- outgoing links. A 304 or an unpublished revision does not renew evidence.
CREATE VIEW corpus.siterank_nodes WITH (security_barrier=true) AS
 SELECT o.id AS origin_id,o.origin,COALESCE(p.observed_pages,0::bigint) AS observed_pages
 FROM crawl.origins o
 LEFT JOIN (
  SELECT d.origin_id,count(*) AS observed_pages
  FROM corpus.link_observations l
  JOIN corpus.documents d ON d.id=l.document_id
  JOIN corpus.revisions r ON r.document_id=d.id AND r.id=l.revision_id
  JOIN crawl.origins src ON src.id=d.origin_id
  WHERE d.allowed AND NOT d.crawl_hidden
   AND d.latest_revision_id=r.id AND d.published_revision_id=r.id
   AND src.allowed AND src.index_approved
   AND r.policy_version=d.policy_version AND r.origin_policy_version=src.policy_version
   AND l.observed_at>current_timestamp-interval '30 days'
   AND l.observed_at<=current_timestamp
  GROUP BY d.origin_id
 ) p ON p.origin_id=o.id
 WHERE o.allowed AND o.index_approved;
REVOKE ALL ON corpus.siterank_nodes FROM PUBLIC;
COMMIT;
