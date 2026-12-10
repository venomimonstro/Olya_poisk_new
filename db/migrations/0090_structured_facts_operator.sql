BEGIN;
CREATE FUNCTION crawl.source_structured_facts(p_origin bigint)
RETURNS TABLE(url text,product text,brand text,model text,price text,currency text,availability text,organization text,address text,service text,published text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $facts$
 SELECT split_part(d.url,'?',1),coalesce(r.structured_facts->>'product_name',''),coalesce(r.structured_facts->>'brand',''),
 coalesce(r.structured_facts->>'model',''),coalesce(r.structured_facts->>'price',''),coalesce(r.structured_facts->>'currency',''),
 coalesce(r.structured_facts->>'availability',''),coalesce(r.structured_facts->>'organization',''),coalesce(r.structured_facts->>'address',''),
 coalesce(r.structured_facts->>'service',''),coalesce(r.structured_facts->>'published','')
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.origin_id=p_origin AND r.structured_facts<>'{}'::jsonb AND r.indexed_at IS NOT NULL
 AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id DESC LIMIT 50
$facts$;
ALTER FUNCTION crawl.source_structured_facts(bigint) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION crawl.source_structured_facts(bigint) FROM PUBLIC;
DO $grant$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
  GRANT EXECUTE ON FUNCTION crawl.source_structured_facts(bigint) TO oly_source_admin;
 END IF;
END
$grant$;
CREATE OR REPLACE FUNCTION corpus.find_products(p_query text,p_region text,p_limit integer)
RETURNS TABLE(document_id bigint,revision_id bigint,origin_id bigint,host text,url text,title text,snippet text,price text,currency text,availability text,updated text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $products$
BEGIN
 IF p_query IS NULL OR octet_length(p_query) NOT BETWEEN 1 AND 1024 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 100 OR octet_length(coalesce(p_region,''))>64 THEN RAISE EXCEPTION 'invalid product query'; END IF;
 RETURN QUERY
 WITH q AS (SELECT plainto_tsquery('pg_catalog.russian'::regconfig,p_query) AS terms),
 native AS MATERIALIZED (
 SELECT d.id AS did,r.id AS rid,d.origin_id AS oid,d.url AS u,r.title AS t,r.snippet AS s,r.description AS descr,
 CASE WHEN fresh.ok THEN coalesce(r.structured_facts->>'price','') ELSE '' END AS cost,
 CASE WHEN fresh.ok THEN coalesce(r.structured_facts->>'currency','') ELSE '' END AS cur,
 CASE WHEN fresh.ok THEN coalesce(r.structured_facts->>'availability','') ELSE '' END AS avail,
 CASE WHEN fresh.ok AND (r.structured_facts ? 'price' OR r.structured_facts ? 'availability')
 THEN to_char(d.last_checked_at AT TIME ZONE 'UTC','DD.MM.YYYY HH24:MI')||' UTC' ELSE '' END AS stamp,
 ts_rank_cd(to_tsvector('pg_catalog.russian'::regconfig,r.title||' '||r.headings),q.terms)::double precision AS rank,
 false AS has_feed
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id AND d.published_revision_id=r.id
 JOIN crawl.origins o ON o.id=d.origin_id CROSS JOIN q
 CROSS JOIN LATERAL (SELECT d.latest_revision_id=r.id AND d.last_checked_at>statement_timestamp()-interval '2 days' AND d.last_checked_at<=statement_timestamp()
 AND (NOT (r.structured_facts ? 'valid_until') OR r.structured_facts->>'valid_until'>=to_char(statement_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD')) AS ok) fresh
 WHERE r.page_kind='product' AND r.indexed_at IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND numnode(q.terms)>0
 AND to_tsvector('pg_catalog.russian'::regconfig,r.title||' '||r.headings) @@ q.terms
 AND NOT EXISTS(SELECT 1 FROM crawl.product_offers f WHERE f.origin_id=d.origin_id AND f.url_hash=d.url_hash AND f.url=d.url AND f.observed_at>statement_timestamp()-interval '2 days' AND f.availability='no'
 AND NOT EXISTS(SELECT 1 FROM crawl.product_offers x WHERE x.origin_id=d.origin_id AND x.url_hash=d.url_hash AND x.url=d.url AND x.observed_at>statement_timestamp()-interval '2 days' AND x.availability<>'no'))
 ORDER BY rank DESC,r.id DESC LIMIT 100
 ), merchant AS MATERIALIZED (
 SELECT d.id AS did,r.id AS rid,d.origin_id AS oid,d.url AS u,f.title AS t,r.snippet AS s,r.description AS descr,
 coalesce(f.price::text,'') AS cost,f.currency AS cur,f.availability AS avail,to_char(f.observed_at AT TIME ZONE 'UTC','DD.MM.YYYY HH24:MI')||' UTC' AS stamp,
 ts_rank_cd(to_tsvector('pg_catalog.russian'::regconfig,f.title||' '||f.brand_model),q.terms)::double precision AS rank,
 true AS has_feed
 FROM crawl.product_offers f JOIN crawl.jobs j ON j.id=f.feed_job_id AND j.origin_id=f.origin_id AND j.sitemap_depth>0 AND j.webmaster_submitted_at IS NOT NULL
 JOIN corpus.documents d ON d.origin_id=f.origin_id AND d.url_hash=f.url_hash AND d.url=f.url
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id CROSS JOIN q
 WHERE f.observed_at>statement_timestamp()-interval '2 days' AND f.availability<>'no' AND r.indexed_at IS NOT NULL
 AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND numnode(q.terms)>0
 AND to_tsvector('pg_catalog.russian'::regconfig,f.title||' '||f.brand_model) @@ q.terms
 ORDER BY rank DESC,f.observed_at DESC,r.id DESC LIMIT 100
 ), combined AS (SELECT * FROM native UNION ALL SELECT * FROM merchant),
 distinct_docs AS (SELECT DISTINCT ON (did) * FROM combined ORDER BY did,has_feed DESC,rank DESC,stamp DESC)
 SELECT c.did,c.rid,c.oid,split_part(split_part(c.u,'://',2),'/',1)::text,c.u::text,c.t::text,c.s::text,c.cost,c.cur,c.avail,c.stamp
 FROM distinct_docs c
 ORDER BY c.rank*(CASE WHEN coalesce(p_region,'') NOT IN ('','Россия') AND corpus.context_region(c.t,c.descr)=p_region THEN 1.5 ELSE 1 END) DESC,c.has_feed DESC,c.rid DESC LIMIT p_limit;
END
$products$;


COMMIT;
