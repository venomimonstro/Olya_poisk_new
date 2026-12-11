\set ON_ERROR_STOP on
BEGIN READ ONLY;
SET LOCAL statement_timeout='15s';
SELECT count(*) AS maps,
 count(*) FILTER(WHERE j.sitemap_checked_at IS NOT NULL) AS checked,
 count(*) FILTER(WHERE j.sitemap_partial) AS partial,
 count(*) FILTER(WHERE j.state='done' AND j.sitemap_partial AND j.due_at<=j.sitemap_checked_at+interval '2 hours') AS early_revisit
FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
WHERE j.sitemap_depth>0 AND o.allowed AND o.index_approved;
SELECT j.sitemap_depth,j.state,count(*) AS maps
FROM crawl.jobs j JOIN crawl.origins o ON o.id=j.origin_id
WHERE j.sitemap_depth>0 AND o.allowed AND o.index_approved
GROUP BY j.sitemap_depth,j.state ORDER BY 1,2;
COMMIT;
