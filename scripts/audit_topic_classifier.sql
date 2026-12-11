\set ON_ERROR_STOP on
\timing on
BEGIN READ ONLY;
SET LOCAL statement_timeout='30s';
\echo === CATEGORY COVERAGE: 1000 CURRENT PUBLISHED DOCUMENTS ===
WITH sample AS MATERIALIZED (
 SELECT r.title,r.description,r.headings,r.page_kind
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id DESC LIMIT 1000
), classified AS MATERIALIZED (
 SELECT corpus.context_category(title,description,headings) AS category,page_kind FROM sample
)
SELECT category,count(*) AS documents,round(100.0*count(*)/nullif(sum(count(*)) OVER(),0),1) AS percent
FROM classified GROUP BY category ORDER BY documents DESC,category;
\echo === PAGE TYPE COVERAGE: SAME SELECTION RULE ===
WITH sample AS MATERIALIZED (
 SELECT r.page_kind FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id DESC LIMIT 1000
)
SELECT page_kind,count(*) AS documents FROM sample GROUP BY page_kind ORDER BY documents DESC;
\echo === BOUNDED SEARCH CONTEXT TIMING: 100 REVISIONS ===
WITH sample AS MATERIALIZED (
 SELECT r.id FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id DESC LIMIT 100
)
SELECT count(*) AS context_rows,count(*) FILTER(WHERE category='Не определена') AS unknown
FROM corpus.search_context(ARRAY(SELECT id FROM sample)) WHERE EXISTS(SELECT 1 FROM sample);
COMMIT;
