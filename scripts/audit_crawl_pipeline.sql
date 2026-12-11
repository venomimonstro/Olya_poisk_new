\set ON_ERROR_STOP on
\pset pager off
BEGIN READ ONLY;
SET LOCAL statement_timeout='20s';
SET LOCAL idle_in_transaction_session_timeout='15s';
\echo === JOBS READY / DEFERRED ===
SELECT CASE WHEN j.sitemap_depth>0 THEN 'sitemap' WHEN j.url=o.origin||'/' THEN 'root' ELSE 'inner' END AS kind,
 count(*) FILTER(WHERE j.state='queued') AS queued,
 count(*) FILTER(WHERE j.state='queued' AND j.due_at<=now() AND j.attempts<5 AND o.next_allowed_at<=now() AND o.http_next_at<=now() AND (o.active_until IS NULL OR o.active_until<=now())) AS scheduler_due_before_budget_and_doc_check,
 count(*) FILTER(WHERE j.state='queued' AND j.due_at>now()) AS deferred,
 count(*) FILTER(WHERE j.state='failed') AS failed,
 count(*) FILTER(WHERE j.state='done') AS done
FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id WHERE o.allowed AND o.index_approved GROUP BY 1 ORDER BY 1;
\echo === PUBLICATION FUNNEL ===
SELECT count(*) AS stored_documents,
 count(*) FILTER(WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version) AS eligible_latest,
 count(*) FILTER(WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND r.indexed_at IS NOT NULL) AS indexed_latest,
 count(*) FILTER(WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND d.published_revision_id=r.id AND r.indexed_at IS NOT NULL) AS published_latest
FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id LEFT JOIN corpus.revisions r ON r.id=d.latest_revision_id AND r.document_id=d.id;
SELECT count(*) AS outbox,count(*) FILTER(WHERE attempts>=10) AS exhausted,count(*) FILTER(WHERE due_at<=now() AND attempts<10) AS due, min(due_at) AS earliest_due FROM corpus.index_outbox;
\echo === CURRENT QUALITY SAMPLE ===
WITH s AS MATERIALIZED(SELECT d.origin_id,r.content_hash,r.title,r.token_count,r.quality_flags,r.schema_types,r.page_kind FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id JOIN crawl.origins o ON o.id=d.origin_id WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND r.indexed_at IS NOT NULL ORDER BY d.id DESC LIMIT 10000)
SELECT count(*) AS sample,count(DISTINCT origin_id) AS sites,count(*) FILTER(WHERE title='') AS empty_title,count(*) FILTER(WHERE token_count<30 AND schema_types=0) AS short_unstructured,count(*) FILTER(WHERE (quality_flags&2)<>0) AS repetitive,count(*)-count(DISTINCT (origin_id,content_hash)) AS exact_same_origin_duplicates FROM s;
SELECT quality_reason,count(*) FROM crawl.jobs WHERE quality_reason<>'' GROUP BY quality_reason ORDER BY count(*) DESC;
COMMIT;
