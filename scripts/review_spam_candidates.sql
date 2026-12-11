\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='20s';
-- Metadata only. Candidate origins are NOT automatically banned by these
-- diagnostics: replicated navigation, legitimate site migration, product
-- templates and syndication can be benign.
\echo === REPEATED NON-PRODUCT CONTENT: LATEST 10000 ELIGIBLE PAGES ===
WITH sample AS MATERIALIZED(
 SELECT d.origin_id,r.content_hash,r.title,r.token_count
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND r.indexed_at IS NOT NULL
 AND r.schema_types&1=0 AND r.page_kind<>'product' AND r.token_count>=100
 ORDER BY d.id DESC LIMIT 10000
), repeated AS (
 SELECT origin_id,count(*) AS copies,count(DISTINCT title) AS different_titles FROM sample GROUP BY origin_id,content_hash HAVING count(*)>=5 AND count(DISTINCT title)>=3
)
SELECT origin_id,sum(copies) AS repeated_pages,max(different_titles) AS title_variations FROM repeated GROUP BY origin_id ORDER BY repeated_pages DESC LIMIT 50;
\echo === HOMEPAGE CHANGED SUBSTANTIALLY: LATEST 2000 ELIGIBLE HOMEPAGES ===
WITH home AS MATERIALIZED(
 SELECT d.id,d.origin_id,r.id AS revision_id,r.title,r.description,r.headings,r.created_at
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.url=o.origin||'/' AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 AND r.indexed_at IS NOT NULL ORDER BY r.id DESC LIMIT 2000
), changes AS (
 SELECT h.origin_id,corpus.context_category(prior.title,prior.description,prior.headings) AS old_category,corpus.context_category(h.title,h.description,h.headings) AS new_category
 FROM home h CROSS JOIN LATERAL (SELECT r.title,r.description,r.headings FROM corpus.revisions r WHERE r.document_id=h.id AND r.id<h.revision_id AND r.indexed_at IS NOT NULL ORDER BY r.id DESC LIMIT 1) prior
)
SELECT origin_id,old_category,new_category FROM changes WHERE old_category<>new_category AND old_category<>'Не определена' AND new_category<>'Не определена' LIMIT 50;
COMMIT;
