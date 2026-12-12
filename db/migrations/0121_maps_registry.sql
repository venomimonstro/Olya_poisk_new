BEGIN;
-- Reuse the source-scoped business registry; no PostGIS dependency on a small VPS.
ALTER TABLE business.branches ADD COLUMN phone text NOT NULL DEFAULT '' CHECK(octet_length(phone)<=320),
 ADD COLUMN email text NOT NULL DEFAULT '' CHECK(octet_length(email)<=254),
 ADD COLUMN hours text NOT NULL DEFAULT '' CHECK(octet_length(hours)<=512),
 ADD COLUMN description text NOT NULL DEFAULT '' CHECK(octet_length(description)<=2000),
 ADD COLUMN category_label text NOT NULL DEFAULT '' CHECK(octet_length(category_label)<=320);
CREATE INDEX business_map_lat_lon ON business.branches(latitude,longitude) WHERE active AND latitude IS NOT NULL;
CREATE INDEX business_map_host_normalized ON business.organizations((regexp_replace(host,'^www[.]',''))) WHERE active AND host<>'';
CREATE TABLE business.map_import_log(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,source_id bigint NOT NULL REFERENCES business.sources(id),
 city text NOT NULL,category text NOT NULL,rows_count integer NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON business.map_import_log FROM PUBLIC;
-- Dedicated narrowly scoped administrative functions; do not grant table writes.
CREATE FUNCTION business.map_sources() RETURNS TABLE(id bigint,label text,approved boolean,rights_reference text,approved_until timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $src$
 SELECT s.id,s.label,s.approved AND s.approved_until>statement_timestamp(),s.rights_reference,s.approved_until FROM business.sources s ORDER BY s.id DESC LIMIT 100
$src$;
CREATE FUNCTION business.map_import_batch(p_source bigint,p_city text,p_category text,p_rows jsonb) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $imp$
DECLARE v jsonb; oid bigint; bid bigint; n integer:=0; stamp timestamptz; h text; website text;
BEGIN
 IF p_source<1 OR p_city !~ '^[a-z0-9_-]{1,64}$' OR p_category !~ '^[a-z0-9_-]{0,64}$' OR jsonb_typeof(p_rows)<>'array' OR jsonb_array_length(p_rows) NOT BETWEEN 1 AND 100 OR octet_length(p_rows::text)>400000 THEN RAISE EXCEPTION 'invalid map batch'; END IF;
 PERFORM 1 FROM business.sources s WHERE s.id=p_source AND s.approved AND s.approved_until>clock_timestamp() FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'source not approved'; END IF;
 FOR v IN SELECT value FROM jsonb_array_elements(p_rows) LOOP
  stamp:=(v->>'observed_at')::timestamptz; website:=coalesce(v->>'website','');h:=coalesce(v->>'host','');
  IF stamp IS NULL OR stamp>clock_timestamp() OR v->>'region' IS DISTINCT FROM p_city OR (p_category<>'' AND v->>'category' IS DISTINCT FROM p_category)
  OR (website<>'' AND (website !~ '^https?://[a-z0-9.-]+(/|$)' OR split_part(split_part(website,'://',2),'/',1)<>h OR h !~ '^[a-z0-9.-]+$'))
  OR (website='' AND h<>'') OR v->>'latitude' IS NULL OR v->>'longitude' IS NULL THEN RAISE EXCEPTION 'invalid map record';END IF;
  INSERT INTO business.organizations(source_id,external_id,name,website,host,category,observed_at)
  VALUES(p_source,v->>'organization_id',v->>'name',website,h,v->>'category',stamp)
  ON CONFLICT(source_id,external_id) DO UPDATE SET name=excluded.name,website=excluded.website,host=excluded.host,category=excluded.category,observed_at=excluded.observed_at
  WHERE business.organizations.active AND business.organizations.observed_at<excluded.observed_at RETURNING id INTO oid;
  IF oid IS NULL THEN SELECT o.id INTO oid FROM business.organizations o WHERE o.source_id=p_source AND o.external_id=v->>'organization_id' AND o.active;END IF;
  IF oid IS NULL THEN CONTINUE;END IF;
  INSERT INTO business.branches(organization_id,source_id,external_id,region,address,latitude,longitude,observed_at,phone,email,hours,description,category_label)
  VALUES(oid,p_source,v->>'branch_id',p_city,coalesce(v->>'address',''),(v->>'latitude')::double precision,(v->>'longitude')::double precision,stamp,
  coalesce(v->>'phone',''),coalesce(v->>'email',''),coalesce(v->>'hours',''),coalesce(v->>'description',''),coalesce(v->>'category_label',''))
  ON CONFLICT(source_id,external_id) DO UPDATE SET region=excluded.region,address=excluded.address,latitude=excluded.latitude,longitude=excluded.longitude,observed_at=excluded.observed_at,phone=excluded.phone,email=excluded.email,hours=excluded.hours,description=excluded.description,category_label=excluded.category_label
  WHERE business.branches.active AND business.branches.organization_id=excluded.organization_id AND business.branches.observed_at<excluded.observed_at RETURNING id INTO bid;
  IF bid IS NULL THEN SELECT b.id INTO bid FROM business.branches b WHERE b.source_id=p_source AND b.external_id=v->>'branch_id' AND b.organization_id=oid AND b.active;END IF;
  IF bid IS NOT NULL THEN n:=n+1;END IF;
 END LOOP;
 IF NOT EXISTS(SELECT 1 FROM business.sources WHERE id=p_source AND approved AND approved_until>clock_timestamp()) THEN RAISE EXCEPTION 'source expired';END IF;
 INSERT INTO business.map_import_log(source_id,city,category,rows_count) VALUES(p_source,p_city,p_category,n);
 RETURN n;
END
$imp$;
CREATE FUNCTION business.map_counts() RETURNS TABLE(region text,branches bigint,websites bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $counts$
 SELECT b.region,count(*),count(*) FILTER(WHERE o.host<>'') FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id JOIN business.sources s ON s.id=b.source_id
 WHERE b.active AND o.active AND s.approved AND s.approved_until>statement_timestamp() AND b.latitude IS NOT NULL GROUP BY b.region ORDER BY count(*) DESC LIMIT 100
$counts$;
CREATE FUNCTION business.map_city_name(p text) RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $city$
 SELECT CASE p WHEN 'moscow' THEN 'Москва' WHEN 'spb' THEN 'Санкт-Петербург' WHEN 'kazan' THEN 'Казань' WHEN 'ekaterinburg' THEN 'Екатеринбург' WHEN 'novosibirsk' THEN 'Новосибирск' WHEN 'krasnodar' THEN 'Краснодар' WHEN 'samara' THEN 'Самара' WHEN 'rostov' THEN 'Ростов-на-Дону' WHEN 'volgograd' THEN 'Волгоград' WHEN 'nizhny' THEN 'Нижний Новгород' WHEN 'ufa' THEN 'Уфа' WHEN 'perm' THEN 'Пермь' WHEN 'chelyabinsk' THEN 'Челябинск' WHEN 'voronezh' THEN 'Воронеж' ELSE NULL END
$city$;
CREATE FUNCTION business.map_site_region(p_host text) RETURNS text LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $geo$
 WITH regions AS (SELECT DISTINCT business.map_city_name(b.region) AS city FROM business.organizations o JOIN business.branches b ON b.organization_id=o.id AND b.source_id=o.source_id JOIN business.sources s ON s.id=o.source_id
 WHERE o.active AND b.active AND s.approved AND s.approved_until>statement_timestamp() AND o.host<>'' AND regexp_replace(o.host,'^www[.]','')=regexp_replace(p_host,'^www[.]','') AND b.latitude IS NOT NULL AND b.observed_at>statement_timestamp()-interval '365 days')
 SELECT CASE WHEN count(*)=1 AND count(city)=1 THEN min(city) WHEN count(*)>1 THEN 'Россия' END FROM regions
$geo$;
CREATE FUNCTION business.map_nearby(p_lat double precision,p_lon double precision,p_radius integer,p_query text,p_category text,p_limit integer)
RETURNS TABLE(id bigint,organization_id bigint,name text,website text,category text,region text,address text,source text,observed_at text,latitude double precision,longitude double precision,distance double precision,phone text,email text,hours text,description text,category_label text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $near$
 WITH candidates AS (
 SELECT b.id,o.id AS organization_id,o.name,o.website,o.category,coalesce(business.map_city_name(b.region),b.region) AS region,b.address,s.label AS source,to_char(least(b.observed_at,o.observed_at) AT TIME ZONE 'UTC','YYYY-MM-DD') AS observed_at,b.latitude,b.longitude,
 12742000*asin(sqrt(least(1.0,greatest(0.0,power(sin(radians(b.latitude-p_lat)/2),2)+cos(radians(p_lat))*cos(radians(b.latitude))*power(sin(radians(b.longitude-p_lon)/2),2))))) AS distance,
 b.phone,b.email,b.hours,b.description,b.category_label
 FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id AND o.source_id=b.source_id JOIN business.sources s ON s.id=b.source_id
 WHERE p_lat BETWEEN -85 AND 85 AND p_lon BETWEEN -180 AND 180 AND p_radius BETWEEN 100 AND 50000 AND p_limit BETWEEN 1 AND 50 AND octet_length(p_query)<=256 AND octet_length(p_category)<=64
 AND b.active AND o.active AND s.approved AND s.approved_until>statement_timestamp() AND b.latitude IS NOT NULL
 AND b.latitude BETWEEN p_lat-p_radius/110000.0 AND p_lat+p_radius/110000.0
 AND (abs(p_lon)>179 OR abs(b.longitude-p_lon)<=p_radius/(110000.0*greatest(0.05,cos(radians(least(89.0,abs(p_lat)+p_radius/110000.0))))))
 AND (p_category='' OR o.category=p_category)
 AND (p_query='' OR to_tsvector('russian'::regconfig,o.name||' '||b.category_label||' '||b.address||' '||b.description) @@ plainto_tsquery('russian'::regconfig,p_query))
 ) SELECT * FROM candidates WHERE distance<=p_radius ORDER BY distance,id LIMIT greatest(0,least(50,p_limit))
$near$;
REVOKE ALL ON FUNCTION business.map_sources(),business.map_import_batch(bigint,text,text,jsonb),business.map_counts(),business.map_city_name(text),business.map_site_region(text),business.map_nearby(double precision,double precision,integer,text,text,integer) FROM PUBLIC;
GRANT USAGE ON SCHEMA business TO oly_source_admin,oly_search,oly_presentation_gate;
GRANT EXECUTE ON FUNCTION business.map_sources(),business.map_counts(),business.map_import_batch(bigint,text,text,jsonb),business.register_source(text,text),business.review_source(bigint,boolean,integer,text),business.hide_branch(bigint,bigint,text) TO oly_source_admin;
GRANT EXECUTE ON FUNCTION business.map_nearby(double precision,double precision,integer,text,text,integer) TO oly_search;
GRANT EXECUTE ON FUNCTION business.map_site_region(text) TO oly_presentation_gate;
CREATE OR REPLACE FUNCTION crawl.site_region(p_origin bigint) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $siteregion$
 WITH origin_row AS (SELECT o.id,o.origin FROM crawl.origins o WHERE o.id=p_origin AND o.allowed AND o.index_approved),
 owner_region AS (SELECT workspace.verified_site_region(o.origin) AS region FROM origin_row o),
 sample AS MATERIALIZED (
 SELECT d.url,r.title,r.description,r.snippet FROM corpus.documents d
 JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.origin_id=p_origin AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY (d.url ~* '/(contacts?|kontakty|kontakti|addresses|contact-us)(/|[.]|$)') DESC,d.id LIMIT 50
 ), classified AS MATERIALIZED (
 SELECT corpus.context_region(title,description||' '||snippet) AS region,
 (url ~* '/(contacts?|kontakty|kontakti|addresses|contact-us)(/|[.]|$)' OR strpos(title,'Контакты')>0 OR strpos(title,'контакты')>0)
 AND (strpos(corpus.geo_normalize(description||' '||snippet),' адрес ')>0 OR strpos(corpus.geo_normalize(description||' '||snippet),' улица ')>0 OR strpos(corpus.geo_normalize(description||' '||snippet),' ул ')>0 OR strpos(corpus.geo_normalize(description||' '||snippet),' проспект ')>0) AS contact_address
 FROM sample
 ), contacts AS (SELECT CASE WHEN count(DISTINCT region)=1 THEN min(region) END AS region FROM classified WHERE contact_address AND region<>'Не определена'),
 repeat_regions AS (SELECT region,count(*) AS n FROM classified WHERE region<>'Не определена' GROUP BY region),
 repeated AS (SELECT CASE WHEN count(*)=1 AND max(n)>=2 THEN min(region) END AS region FROM repeat_regions)
 SELECT coalesce((SELECT region FROM owner_region),(SELECT business.map_site_region(split_part(o.origin,'://',2)) FROM origin_row o),(SELECT CASE WHEN region IN ('Несколько регионов','Россия / федеральный') THEN 'Россия' ELSE region END FROM contacts),(SELECT CASE WHEN region IN ('Несколько регионов','Россия / федеральный') THEN 'Россия' ELSE region END FROM repeated),'Россия')
$siteregion$;

COMMIT;
