BEGIN;
CREATE TABLE business.map_cities(
 code text PRIMARY KEY CHECK(code~'^[a-z0-9_-]{1,64}$'),name text NOT NULL CHECK(octet_length(name) BETWEEN 1 AND 64),
 lat double precision NOT NULL CHECK(lat BETWEEN -85 AND 85),lon double precision NOT NULL CHECK(lon BETWEEN -180 AND 180),
 region_id text NOT NULL DEFAULT '' CHECK(region_id~'^[0-9]{0,20}$')
);
INSERT INTO business.map_cities(code,name,lat,lon) VALUES
 ('moscow','Москва',55.7558,37.6173),('spb','Санкт-Петербург',59.9343,30.3351),('kazan','Казань',55.7961,49.1064),('ekaterinburg','Екатеринбург',56.8389,60.6057),('novosibirsk','Новосибирск',55.0084,82.9357),('krasnodar','Краснодар',45.0355,38.9753),('samara','Самара',53.1959,50.1002),('rostov','Ростов-на-Дону',47.2357,39.7015),('volgograd','Волгоград',48.708,44.5133),('nizhny','Нижний Новгород',56.3269,44.0059),('ufa','Уфа',54.7388,55.9721),('perm','Пермь',58.0105,56.2502),('chelyabinsk','Челябинск',55.1644,61.4368),('voronezh','Воронеж',51.6608,39.2003);
CREATE UNIQUE INDEX map_city_region_id ON business.map_cities(region_id) WHERE region_id<>'';
CREATE TABLE business.map_city_sync(singleton boolean PRIMARY KEY CHECK(singleton),pending boolean NOT NULL DEFAULT false,message text NOT NULL DEFAULT '',updated_at timestamptz NOT NULL DEFAULT now());
INSERT INTO business.map_city_sync(singleton) VALUES(true);
REVOKE ALL ON business.map_cities,business.map_city_sync FROM PUBLIC;
CREATE OR REPLACE FUNCTION business.map_city_name(p text) RETURNS text LANGUAGE sql STABLE SET search_path=pg_catalog AS $city$ SELECT name FROM business.map_cities WHERE code=p $city$;
CREATE FUNCTION business.map_city_list() RETURNS TABLE(code text,name text,lat double precision,lon double precision,region_id text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $list$ SELECT c.code,c.name,c.lat,c.lon,c.region_id FROM business.map_cities c ORDER BY c.name,c.code LIMIT 2000 $list$;
CREATE FUNCTION business.map_sync_request() RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $req$ UPDATE business.map_city_sync SET pending=true,message='Ожидает загрузки списка регионов',updated_at=clock_timestamp() WHERE singleton $req$;
CREATE FUNCTION business.map_sync_state() RETURNS TABLE(pending boolean,message text) LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $state$ SELECT s.pending,s.message FROM business.map_city_sync s WHERE singleton $state$;
CREATE FUNCTION business.map_sync_finish(p_cities jsonb,p_message text) RETURNS integer LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $sync$
DECLARE v jsonb;n integer:=0;chosen text;rid text;
BEGIN
 IF jsonb_typeof(p_cities)<>'array' OR jsonb_array_length(p_cities)>2000 OR length(p_message)>300 THEN RAISE EXCEPTION 'invalid cities';END IF;
 PERFORM 1 FROM business.map_city_sync WHERE singleton FOR UPDATE;
 FOR v IN SELECT value FROM jsonb_array_elements(p_cities) LOOP
  rid:=v->>'region_id';IF rid !~ '^[0-9]{1,20}$' OR octet_length(v->>'name') NOT BETWEEN 1 AND 64 THEN RAISE EXCEPTION 'invalid region';END IF;
  SELECT c.code INTO chosen FROM business.map_cities c WHERE c.region_id=rid OR (c.region_id='' AND lower(c.name)=lower(v->>'name')) ORDER BY (c.region_id=rid) DESC LIMIT 1;
  IF chosen IS NULL THEN chosen:='g2-'||rid;END IF;
  INSERT INTO business.map_cities(code,name,lat,lon,region_id) VALUES(chosen,v->>'name',(v->>'lat')::double precision,(v->>'lon')::double precision,rid)
  ON CONFLICT(code) DO UPDATE SET name=excluded.name,lat=excluded.lat,lon=excluded.lon,region_id=excluded.region_id;
  n:=n+1;
 END LOOP;
 UPDATE business.map_city_sync SET pending=false,message=p_message,updated_at=clock_timestamp() WHERE singleton;
 RETURN n;
END
$sync$;
CREATE OR REPLACE FUNCTION business.map_api_start(p_source bigint,p_city text,p_rubric text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $api$
DECLARE v bigint;
BEGIN
 IF (p_city<>'all' AND business.map_city_name(p_city) IS NULL) OR p_rubric !~ '^[0-9]{0,20}$' THEN RAISE EXCEPTION 'invalid map task';END IF;
 PERFORM pg_advisory_xact_lock(187823106,123);
 IF NOT EXISTS(SELECT 1 FROM business.sources WHERE id=p_source AND approved AND approved_until>clock_timestamp()) THEN RAISE EXCEPTION 'source not approved';END IF;
 IF (SELECT count(*) FROM business.map_api_jobs WHERE state IN ('queued','paused','error'))>=2500 THEN RAISE EXCEPTION 'queue full';END IF;
 WITH fresh AS (
 INSERT INTO business.map_api_jobs(source_id,city,rubric_id) SELECT p_source,c.code,p_rubric FROM business.map_cities c
 WHERE (p_city='all' OR c.code=p_city) AND NOT EXISTS(SELECT 1 FROM business.map_api_jobs j WHERE j.source_id=p_source AND j.city=c.code AND j.rubric_id=p_rubric AND j.state IN ('queued','paused','error'))
 RETURNING id) SELECT coalesce(min(id),0) INTO v FROM fresh;RETURN v;
END
$api$;
REVOKE ALL ON FUNCTION business.map_city_list(),business.map_sync_request(),business.map_sync_state(),business.map_sync_finish(jsonb,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION business.map_city_list() TO oly_search,oly_source_admin;
GRANT EXECUTE ON FUNCTION business.map_sync_request(),business.map_sync_state(),business.map_sync_finish(jsonb,text) TO oly_source_admin;
COMMIT;
