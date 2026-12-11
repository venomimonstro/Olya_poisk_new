BEGIN;
-- Keep the existing product search signature intact. A wrapper supplies
-- image URL metadata only, never server-side image bytes.
CREATE FUNCTION corpus.find_products_with_images(p_query text,p_region text,p_limit integer)
RETURNS TABLE(document_id bigint,revision_id bigint,origin_id bigint,host text,url text,title text,snippet text,price text,currency text,availability text,updated text,picture text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.document_id,c.revision_id,c.origin_id,c.host,c.url,c.title,c.snippet,c.price,c.currency,c.availability,c.updated,
 coalesce(nullif(f.picture,''),r.structured_facts->>'picture','')
 FROM corpus.find_products(p_query,p_region,p_limit) c
 JOIN corpus.revisions r ON r.id=c.revision_id
 LEFT JOIN LATERAL (
  SELECT o.picture FROM crawl.product_offers o JOIN crawl.jobs j ON j.id=o.feed_job_id AND j.origin_id=o.origin_id
  WHERE o.origin_id=c.origin_id AND o.url=c.url AND o.url_hash=sha256(convert_to(c.url,'UTF8'))
  AND j.webmaster_submitted_at IS NOT NULL AND o.observed_at>statement_timestamp()-interval '2 days' AND o.availability<>'no'
  AND o.picture<>''
  ORDER BY o.observed_at DESC,o.feed_job_id LIMIT 1
 ) f ON true
$$;
ALTER FUNCTION corpus.find_products_with_images(text,text,integer) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.find_products_with_images(text,text,integer) FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN
 GRANT EXECUTE ON FUNCTION corpus.find_products_with_images(text,text,integer) TO oly_search;
 END IF;
END $$;
COMMIT;
