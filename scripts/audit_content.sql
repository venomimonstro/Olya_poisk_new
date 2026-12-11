\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='15s';
SELECT current_setting('server_encoding') AS server_encoding,current_setting('client_encoding') AS client_encoding;
\echo === SOURCE ADMISSION ===
SELECT count(*) AS total,count(*) FILTER(WHERE allowed AND index_approved) AS approved,
 count(*) FILTER(WHERE NOT(allowed AND index_approved)) AS pending_or_blocked FROM crawl.origins;
\echo === QUEUE STATES ===
SELECT state,CASE WHEN sitemap_depth>0 THEN 'sitemap' ELSE 'page' END AS kind,count(*) FROM crawl.jobs GROUP BY state,2 ORDER BY state,2;
\echo === UNRESOLVED QUALITY REJECTIONS ===
SELECT quality_reason,count(*) AS jobs,max(quality_rejected_at) AS last_observed FROM crawl.jobs WHERE quality_reason<>'' GROUP BY quality_reason ORDER BY jobs DESC;
\echo === RECENT QUALITY REJECTIONS (UP TO 30) ===
SELECT origin_id,split_part(url,'?',1) AS url,quality_reason,quality_rejected_at,due_at FROM crawl.jobs WHERE quality_reason<>'' ORDER BY quality_rejected_at DESC LIMIT 30;
\echo === PUBLISHED DOCUMENTS ===
SELECT count(*) AS total,count(*) FILTER(WHERE published_revision_id IS NOT NULL AND allowed AND NOT crawl_hidden) AS published FROM corpus.documents;
\echo === URL AUDIT: LATEST 5000 JOBS, NOT THE ENTIRE FRONTIER ===
WITH sample AS (SELECT id,url,CASE WHEN sitemap_depth>0 THEN 'sitemap' ELSE 'page' END AS kind FROM crawl.jobs ORDER BY id DESC LIMIT 5000),
tagged AS (
 SELECT id,url,CASE
  WHEN kind='sitemap' THEN 'sitemap'
  WHEN split_part(url,'?',1) ~* '/(wp-admin|wp-json|wp-content|wp-includes|login|logout|register|account|cart|checkout|search|ajax|api|feed|rss|print|wishlist|compare|captcha)(/|[.]|$)' THEN 'service_or_duplicate_route'
  WHEN split_part(url,'?',1) ~* '[.](css|js|json|xml|rss|png|jpg|jpeg|webp|avif|gif|svg|pdf|zip|gz|woff2?|ttf|mp4|mp3|csv|txt|docx?|xlsx?|sql|bak|log)$' THEN 'non_html_resource'
  WHEN position('?' in url)>0 THEN 'query_parameter_review'
  ELSE 'normal_page_candidate' END AS class
 FROM sample)
SELECT class,count(*) FROM tagged GROUP BY class ORDER BY count(*) DESC;
\echo === EXAMPLES OF SUSPECT URLS (UP TO 30; QUERY STRINGS REMOVED) ===
SELECT id,state,kind,split_part(url,'?',1) AS url
 FROM (SELECT id,state,CASE WHEN sitemap_depth>0 THEN 'sitemap' ELSE 'page' END AS kind,url FROM crawl.jobs ORDER BY id DESC LIMIT 5000) j
 WHERE kind='page' AND (split_part(url,'?',1) ~* '/(wp-admin|wp-json|wp-content|wp-includes|login|logout|register|account|cart|checkout|search|ajax|api|feed|rss|print|wishlist|compare|captcha)(/|[.]|$)' OR split_part(url,'?',1) ~* '[.](css|js|json|xml|rss|png|jpg|jpeg|webp|avif|gif|svg|pdf|zip|gz|woff2?|ttf|mp4|mp3|csv|txt|sql|bak|log)$' OR position('?' in url)>0)
 ORDER BY id DESC LIMIT 30;
\echo === SAMPLE OF PUBLISHED REVISIONS (UP TO 5000) ===
WITH sample AS (
 SELECT r.id,r.title,r.description,r.snippet,r.token_count,r.quality_flags,r.heading_profile
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id
 WHERE d.allowed AND NOT d.crawl_hidden ORDER BY d.id DESC LIMIT 5000)
SELECT count(*) AS sample_size,count(*) FILTER(WHERE title='') AS empty_title,
 count(*) FILTER(WHERE description='') AS empty_description,
 count(*) FILTER(WHERE snippet LIKE '%{{%') AS template_artifacts,
 count(*) FILTER(WHERE token_count<20) AS short_content,
 count(*) FILTER(WHERE (quality_flags & 2)<>0) AS repetitive
 FROM sample;
\echo === DUPLICATE EVIDENCE: UP TO 5000 CURRENT PUBLISHED REVISIONS ===
WITH sample AS MATERIALIZED(
 SELECT d.origin_id,r.content_hash,r.canonical_hash,r.page_kind,r.schema_types
 FROM corpus.documents d JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.published_revision_id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id DESC LIMIT 5000
)
SELECT count(*) AS sampled_documents,count(DISTINCT content_hash) AS distinct_text_blocks,
 count(*)-count(DISTINCT (origin_id,content_hash)) AS same_origin_repeated_text,
 count(*) FILTER(WHERE canonical_hash<>'') AS with_canonical_hint,
 count(*) FILTER(WHERE (schema_types & 1)=1) AS protected_product_pages
 FROM sample;
\echo === STRUCTURED FACTS: UP TO 5000 PUBLISHED REVISIONS ===
WITH sample AS (SELECT r.structured_facts AS f FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id WHERE d.allowed AND NOT d.crawl_hidden ORDER BY d.id DESC LIMIT 5000)
SELECT count(*) AS sampled,count(*) FILTER(WHERE f<>'{}'::jsonb) AS with_facts,
 count(*) FILTER(WHERE f ? 'price') AS price_observations,count(*) FILTER(WHERE f ? 'address') AS addresses,
 count(*) FILTER(WHERE f ? 'published') AS dates,count(*) FILTER(WHERE f ? 'service') AS services FROM sample;
\echo === SOURCE COVERAGE AND RETAINED SLOT PRESSURE ===
SELECT o.origin,o.discovery_limit,count(j.id) AS retained,count(j.id) FILTER(WHERE j.sitemap_depth=0 AND j.state='queued') AS queued_pages,count(j.id) FILTER(WHERE j.sitemap_depth=0 AND j.state='done') AS completed_pages
FROM crawl.origins o LEFT JOIN crawl.jobs j ON j.origin_id=o.id WHERE o.allowed AND o.index_approved GROUP BY o.id,o.origin,o.discovery_limit ORDER BY retained DESC LIMIT 50;
\echo === SOURCE PROFILES: UP TO 100 MOST RECENT APPROVED ORIGINS ===
SELECT o.origin,c.category,c.region,c.sample_count
FROM crawl.source_contexts(ARRAY(SELECT id FROM crawl.origins WHERE allowed AND index_approved ORDER BY id DESC LIMIT 100)) c
JOIN crawl.origins o ON o.id=c.origin_id
ORDER BY c.sample_count DESC,o.origin;
\echo === CRAWL PATH MIX: LATEST 5000 JOBS ===
WITH sample AS (SELECT origin_id,url,state,sitemap_depth FROM crawl.jobs ORDER BY id DESC LIMIT 5000),
routes AS (
 SELECT o.origin,CASE WHEN j.sitemap_depth>0 THEN 'sitemap'
 WHEN split_part(j.url,'?',1) ~* '/(tag|tags|author|authors|archive|archives|page|pages|category|about|contacts|contact|privacy|terms|policy|agreement|delivery|payment|help|faq)(/|[.]|$)' THEN 'service_or_listing'
 WHEN split_part(j.url,'?',1) ~ '^https?://[^/]+/?$' THEN 'home'
 ELSE 'content_or_unknown' END AS route,j.state FROM sample j JOIN crawl.origins o ON o.id=j.origin_id)
SELECT origin,route,state,count(*) FROM routes GROUP BY origin,route,state ORDER BY count(*) DESC LIMIT 60;
\echo === ACTUAL RECENT INDEXED TITLES AND URLS: UP TO 40 ===
SELECT split_part(d.url,'?',1) AS url,r.title AS title,
 corpus.context_category(r.title,r.description,r.headings) AS category,
 corpus.context_region(r.title,r.description) AS geo,
 r.token_count,(r.snippet LIKE '%{{%') AS template_noise
FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id JOIN crawl.origins o ON o.id=d.origin_id
WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version ORDER BY d.id DESC LIMIT 40;
COMMIT;
