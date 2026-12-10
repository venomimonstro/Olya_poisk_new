BEGIN;
-- Offers are bounded observations by the trusted, lease-authorized crawler.
-- They never authorize publication independently of the current web revision.
CREATE TABLE crawl.product_offers(
 feed_job_id bigint NOT NULL REFERENCES crawl.jobs(id) ON DELETE CASCADE,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id) ON DELETE CASCADE,
 url_hash bytea NOT NULL CHECK(octet_length(url_hash)=32),
 url text NOT NULL CHECK(octet_length(url) BETWEEN 1 AND 4096),
 title text NOT NULL CHECK(octet_length(title) BETWEEN 1 AND 1024),
 brand_model text NOT NULL DEFAULT '' CHECK(octet_length(brand_model)<=512),
 price numeric(16,2) CHECK(price>0),
 currency text NOT NULL DEFAULT '' CHECK(currency IN ('','RUB','USD','EUR','KZT','BYN','CNY')),
 availability text NOT NULL DEFAULT '' CHECK(availability IN ('','yes','no')),
 picture text NOT NULL DEFAULT '' CHECK(octet_length(picture)<=2048),
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(feed_job_id,url_hash),
 CHECK((price IS NULL AND currency='') OR (price IS NOT NULL AND currency<>''))
);
CREATE INDEX product_offer_lookup ON crawl.product_offers(origin_id,url_hash,observed_at DESC);
CREATE INDEX product_offer_terms ON crawl.product_offers USING gin(to_tsvector('pg_catalog.russian'::regconfig,title||' '||brand_model));
CREATE INDEX published_product_terms ON corpus.revisions USING gin(to_tsvector('pg_catalog.russian'::regconfig,title||' '||headings))
 WHERE page_kind='product' AND indexed_at IS NOT NULL;
GRANT SELECT ON crawl.product_offers TO oly_presentation_gate;
GRANT SELECT(page_kind) ON corpus.revisions TO oly_presentation_gate;
GRANT SELECT(url_hash) ON corpus.documents TO oly_presentation_gate;
GRANT SELECT(id,origin_id,sitemap_depth,webmaster_submitted_at) ON crawl.jobs TO oly_presentation_gate;
CREATE FUNCTION corpus.find_products(p_query text,p_region text,p_limit integer)
RETURNS TABLE(document_id bigint,revision_id bigint,origin_id bigint,host text,url text,title text,snippet text,price text,currency text,availability text,updated text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $products$
BEGIN
 IF p_query IS NULL OR octet_length(p_query) NOT BETWEEN 1 AND 1024 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 100 OR octet_length(coalesce(p_region,''))>64 THEN RAISE EXCEPTION 'invalid product query'; END IF;
 RETURN QUERY
 WITH q AS (SELECT plainto_tsquery('pg_catalog.russian'::regconfig,p_query) AS terms),
 native AS MATERIALIZED (
 SELECT d.id AS did,r.id AS rid,d.origin_id AS oid,d.url AS u,r.title AS t,r.snippet AS s,r.description AS descr,
 ''::text AS cost,''::text AS cur,''::text AS avail,''::text AS stamp,
 ts_rank_cd(to_tsvector('pg_catalog.russian'::regconfig,r.title||' '||r.headings),q.terms)::double precision AS rank,
 false AS has_feed
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id AND d.published_revision_id=r.id
 JOIN crawl.origins o ON o.id=d.origin_id CROSS JOIN q
 WHERE r.page_kind='product' AND r.indexed_at IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version AND numnode(q.terms)>0
 AND to_tsvector('pg_catalog.russian'::regconfig,r.title||' '||r.headings) @@ q.terms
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
 WHERE f.observed_at>statement_timestamp()-interval '8 days' AND f.availability<>'no' AND r.indexed_at IS NOT NULL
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
ALTER FUNCTION corpus.find_products(text,text,integer) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.find_products(text,text,integer) FROM PUBLIC;
DO $grants$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN GRANT EXECUTE ON FUNCTION corpus.find_products(text,text,integer) TO oly_search; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN GRANT SELECT,INSERT,UPDATE,DELETE ON crawl.product_offers TO oly_crawl; END IF;
END
$grants$;
COMMIT;
