BEGIN;
CREATE TABLE business.map_api_jobs(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,source_id bigint NOT NULL REFERENCES business.sources(id),
 city text NOT NULL,region_id text NOT NULL DEFAULT '',rubric_id text NOT NULL DEFAULT '',
 rubric_ids text[] NOT NULL DEFAULT '{}',rubric_index integer NOT NULL DEFAULT 1,
 page integer NOT NULL DEFAULT 1, state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','paused','done','error')),
 scanned bigint NOT NULL DEFAULT 0, imported bigint NOT NULL DEFAULT 0, discovered bigint NOT NULL DEFAULT 0,
 message text NOT NULL DEFAULT '',updated_at timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON business.map_api_jobs FROM PUBLIC;
CREATE FUNCTION business.map_api_start(p_source bigint,p_city text,p_rubric text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $api$
DECLARE v bigint;
BEGIN
 IF business.map_city_name(p_city) IS NULL OR p_rubric !~ '^[0-9]{0,12}$' THEN RAISE EXCEPTION 'invalid map task';END IF;
 PERFORM pg_advisory_xact_lock(187823106,123);
 IF NOT EXISTS(SELECT 1 FROM business.sources WHERE id=p_source AND approved AND approved_until>clock_timestamp()) THEN RAISE EXCEPTION 'source not approved';END IF;
 IF (SELECT count(*) FROM business.map_api_jobs WHERE state='queued')>=50 THEN RAISE EXCEPTION 'queue full';END IF;
 INSERT INTO business.map_api_jobs(source_id,city,rubric_id) VALUES(p_source,p_city,p_rubric) RETURNING id INTO v;RETURN v;
END
$api$;
CREATE FUNCTION business.map_api_list() RETURNS SETOF business.map_api_jobs LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $list$ SELECT * FROM business.map_api_jobs ORDER BY id DESC LIMIT 100 $list$;
CREATE FUNCTION business.map_api_next() RETURNS SETOF business.map_api_jobs LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $next$ SELECT j.* FROM business.map_api_jobs j WHERE j.state='queued' ORDER BY j.updated_at,j.id LIMIT 1 $next$;
CREATE FUNCTION business.map_api_control(p_id bigint,p_action text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $control$
BEGIN
 IF p_action='pause' THEN UPDATE business.map_api_jobs SET state='paused',updated_at=clock_timestamp() WHERE id=p_id AND state='queued';
 ELSIF p_action='resume' THEN UPDATE business.map_api_jobs SET state='queued',message='',updated_at=clock_timestamp() WHERE id=p_id AND state IN ('paused','error');
 ELSE RAISE EXCEPTION 'invalid action';END IF;
END
$control$;
CREATE FUNCTION business.map_api_plan(p_id bigint,p_region text,p_rubrics text[]) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $plan$
BEGIN
 IF p_region !~ '^[0-9]{1,12}$' OR cardinality(p_rubrics) NOT BETWEEN 1 AND 10000 OR EXISTS(SELECT 1 FROM unnest(p_rubrics) x(v) WHERE v IS NULL OR v !~ '^[0-9]{1,12}$') THEN RAISE EXCEPTION 'invalid plan';END IF;
 UPDATE business.map_api_jobs SET region_id=p_region,rubric_ids=p_rubrics,updated_at=clock_timestamp() WHERE id=p_id AND region_id='' AND state='queued';RETURN FOUND;
END
$plan$;
CREATE FUNCTION business.map_api_progress(p_id bigint,p_idx integer,p_page integer,p_scanned integer,p_imported integer,p_discovered integer,p_advance boolean,p_error text) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $progress$
BEGIN
 IF p_scanned NOT BETWEEN 0 AND 50 OR p_imported NOT BETWEEN 0 AND p_scanned OR p_discovered NOT BETWEEN 0 AND p_imported OR length(p_error)>300 THEN RAISE EXCEPTION 'invalid progress';END IF;
 UPDATE business.map_api_jobs SET scanned=scanned+p_scanned,imported=imported+p_imported,discovered=discovered+p_discovered,
 rubric_index=CASE WHEN p_error<>'' THEN rubric_index WHEN p_advance THEN rubric_index+1 ELSE rubric_index END,
 page=CASE WHEN p_error<>'' THEN page WHEN p_advance THEN 1 ELSE page+1 END,
 state=CASE WHEN state='paused' THEN state WHEN p_error<>'' THEN 'error' WHEN p_advance AND rubric_index>=cardinality(rubric_ids) THEN 'done' ELSE 'queued' END,
 message=p_error,updated_at=clock_timestamp()
 WHERE id=p_id AND rubric_index=p_idx AND page=p_page AND state IN ('queued','paused');RETURN FOUND;
END
$progress$;
REVOKE ALL ON FUNCTION business.map_api_start(bigint,text,text),business.map_api_list(),business.map_api_next(),business.map_api_control(bigint,text),business.map_api_plan(bigint,text,text[]),business.map_api_progress(bigint,integer,integer,integer,integer,integer,boolean,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION business.map_api_start(bigint,text,text),business.map_api_list(),business.map_api_next(),business.map_api_control(bigint,text),business.map_api_plan(bigint,text,text[]),business.map_api_progress(bigint,integer,integer,integer,integer,integer,boolean,text) TO oly_source_admin;
COMMIT;
