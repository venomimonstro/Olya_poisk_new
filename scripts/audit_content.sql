\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='15s';
\echo === SOURCE ADMISSION ===
SELECT count(*) AS total,count(*) FILTER(WHERE allowed AND index_approved) AS approved,
 count(*) FILTER(WHERE NOT(allowed AND index_approved)) AS pending_or_blocked FROM crawl.origins;
\echo === QUEUE STATES ===
SELECT state,CASE WHEN sitemap_depth>0 THEN 'sitemap' ELSE 'page' END AS kind,count(*) FROM crawl.jobs GROUP BY state,2 ORDER BY state,2;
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
SELECT id,state,kind,left(split_part(url,'?',1),200) AS url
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
COMMIT;
