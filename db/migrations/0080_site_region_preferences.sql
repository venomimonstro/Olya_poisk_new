BEGIN;
CREATE TABLE workspace.property_regions(
 property_id uuid PRIMARY KEY REFERENCES workspace.properties(id) ON DELETE CASCADE,
 region text NOT NULL CHECK(region IN ('','Россия','Москва','Санкт-Петербург','Казань','Екатеринбург','Новосибирск','Краснодар','Самара','Ростов-на-Дону','Волгоград','Нижний Новгород','Уфа','Пермь','Челябинск','Воронеж')),
 proof_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON workspace.property_regions FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON workspace.property_regions TO oly_workspace_gate;
CREATE FUNCTION workspace.set_property_region(p_session bytea,p_project uuid,p_property uuid,p_region text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $setregion$
DECLARE proof timestamptz;
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 SELECT p.verified_at INTO proof FROM workspace.properties p WHERE p.id=p_property AND p.project_id=p_project
 AND p.revoked_at IS NULL AND p.verified_at IS NOT NULL AND p.verification_expires_at>clock_timestamp() FOR UPDATE;
 IF proof IS NULL THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 INSERT INTO workspace.property_regions(property_id,region,proof_at) VALUES(p_property,p_region,proof)
 ON CONFLICT(property_id) DO UPDATE SET region=excluded.region,proof_at=excluded.proof_at,updated_at=clock_timestamp();
END
$setregion$;
CREATE FUNCTION workspace.list_property_regions(p_session bytea,p_project uuid)
RETURNS TABLE(property_id uuid,region text) LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $listregion$
BEGIN
 PERFORM workspace.team_owner(p_session,p_project);
 RETURN QUERY SELECT p.id,g.region FROM workspace.properties p JOIN workspace.property_regions g ON g.property_id=p.id
 WHERE p.project_id=p_project AND p.revoked_at IS NULL AND p.verified_at=g.proof_at AND p.verification_expires_at>clock_timestamp();
END
$listregion$;
CREATE FUNCTION workspace.verified_site_region(p_origin text) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $readregion$
 SELECT CASE WHEN count(DISTINCT g.region)=1 THEN min(g.region) ELSE NULL END
 FROM workspace.properties p JOIN workspace.property_regions g ON g.property_id=p.id
 WHERE p.origin=p_origin AND p.revoked_at IS NULL AND p.verified_at=g.proof_at AND p.verification_expires_at>statement_timestamp() AND g.region<>''
$readregion$;
ALTER FUNCTION workspace.set_property_region(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
ALTER FUNCTION workspace.list_property_regions(bytea,uuid) OWNER TO oly_workspace_gate;
ALTER FUNCTION workspace.verified_site_region(text) OWNER TO oly_workspace_gate;
REVOKE ALL ON FUNCTION workspace.set_property_region(bytea,uuid,uuid,text),workspace.list_property_regions(bytea,uuid),workspace.verified_site_region(text) FROM PUBLIC;
GRANT USAGE ON SCHEMA workspace TO oly_presentation_gate;
GRANT EXECUTE ON FUNCTION workspace.verified_site_region(text) TO oly_presentation_gate;
CREATE FUNCTION crawl.site_region(p_origin bigint) RETURNS text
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
 SELECT coalesce((SELECT region FROM owner_region),(SELECT CASE WHEN region IN ('Несколько регионов','Россия / федеральный') THEN 'Россия' ELSE region END FROM contacts),(SELECT CASE WHEN region IN ('Несколько регионов','Россия / федеральный') THEN 'Россия' ELSE region END FROM repeated),'Россия')
$siteregion$;
ALTER FUNCTION crawl.site_region(bigint) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION crawl.site_region(bigint) FROM PUBLIC;
CREATE FUNCTION corpus.search_context_regional(p_ids bigint[])
RETURNS TABLE(document_id bigint,revision_id bigint,title text,description text,headings text,heading_profile text,snippet text,category text,region text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $regional$
 WITH base AS MATERIALIZED (SELECT * FROM corpus.search_context(p_ids)), site_ids AS MATERIALIZED (
 SELECT DISTINCT d.origin_id FROM base b JOIN corpus.documents d ON d.id=b.document_id WHERE b.region='Не определена'
 ), profiles AS MATERIALIZED (SELECT origin_id,crawl.site_region(origin_id) AS region FROM site_ids)
 SELECT b.document_id,b.revision_id,b.title,b.description,b.headings,b.heading_profile,b.snippet,b.category,
 CASE WHEN b.region='Не определена' THEN coalesce(p.region,'Россия') ELSE b.region END
 FROM base b JOIN corpus.documents d ON d.id=b.document_id LEFT JOIN profiles p ON p.origin_id=d.origin_id
$regional$;
ALTER FUNCTION corpus.search_context_regional(bigint[]) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.search_context_regional(bigint[]) FROM PUBLIC;
DO $grants$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN GRANT EXECUTE ON FUNCTION corpus.search_context_regional(bigint[]) TO oly_search; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN GRANT EXECUTE ON FUNCTION crawl.site_region(bigint) TO oly_source_admin; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN GRANT EXECUTE ON FUNCTION workspace.set_property_region(bytea,uuid,uuid,text),workspace.list_property_regions(bytea,uuid) TO oly_workspace; END IF;
END
$grants$;
COMMIT;
