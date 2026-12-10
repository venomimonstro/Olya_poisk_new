BEGIN;
-- Lightweight, versioned heuristics over already published metadata.
-- Geographic labels are text evidence, not verified business addresses.
CREATE FUNCTION corpus.context_category(p_title text,p_description text,p_headings text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 WITH rules(category,pattern) AS (VALUES
 ('Авто и мото','(автомобил|автосервис|автозапчаст|автодилер|автоновост|автомоб|мотоцикл|bmw|mercedes|toyota|volkswagen|hyundai|лада)'),
 ('Недвижимость','(недвижимост|квартир|ипотек|жилой комплекс|риелтор|новостро)'),
 ('Здоровье','(медицин|стоматолог|клиник|лечени|врач|диагностик|аптек)'),
 ('Образование','(обучени|университет|школа|школе|курс[ыа]|репетитор|образовани)'),
 ('Строительство и ремонт','(строительств|стройматериал|ремонт квартир|кровл|сантехник|фасад)'),
 ('ИТ и связь','(программирован|разработка сайт|хостинг|программное обеспечени|кибербезопас|телеком|интернет-маркетинг)'),
 ('Финансы','(банковск|кредит|вклад|страховани|инвестиц|бухгалтер)'),
 ('Путешествия','(туризм|туристическ|гостиниц|отел[ьи]|авиабилет|путешеств)'),
 ('Спорт','(спортивн|футбол|хоккей|тренировк|фитнес|плавани)'),
 ('Еда и рестораны','(ресторан|кафе|кулинар|рецепт|доставка еды|продукты питан)'),
 ('Красота','(салон красоты|косметолог|маникюр|парикмахер|косметик)'),
 ('Работа','(ваканси|трудоустройств|поиск работы|резюме|рекрутинг)'),
 ('Торговля','(интернет-магазин|оптовая торговля|розничная торговля|маркетплейс|каталог товаров)'),
 ('СМИ','(новостное издани|информационное агентство|газета|новости россии|средств[ао] массовой информации)')
 ), scores AS (
 SELECT category,
 (CASE WHEN coalesce(p_title,'') ~* pattern THEN 4 ELSE 0 END)+
 (CASE WHEN coalesce(p_description,'') ~* pattern THEN 2 ELSE 0 END)+
 (CASE WHEN coalesce(p_headings,'') ~* pattern THEN 1 ELSE 0 END) AS score
 FROM rules
 ), ranked AS (SELECT category,score,rank() OVER(ORDER BY score DESC) AS pos FROM scores)
 SELECT CASE WHEN count(*)=1 AND max(score)>=2 THEN max(category) ELSE 'Не определена' END FROM ranked WHERE pos=1
$$;
CREATE FUNCTION corpus.context_region(p_title text,p_description text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 WITH text_input AS (SELECT coalesce(p_title,'')||' '||coalesce(p_description,'') AS s),
 rules(region,pattern) AS (VALUES
 ('Москва','(москва|москве|москвы|московск[а-я]+|moscow)'),
 ('Санкт-Петербург','(санкт[ -]петербург|петербург[ае]?|\mспб\M)'),
 ('Казань','(казань|казани|казанск[а-я]+)'),
 ('Екатеринбург','(екатеринбург[ае]?|екатеринбургск[а-я]+)'),
 ('Новосибирск','(новосибирск[ае]?|новосибирск[а-я]+)'),
 ('Краснодар','(краснодар[ае]?|краснодарск[а-я]+)'),
 ('Самара','(самара|самаре|самарск[а-я]+)'),
 ('Ростов-на-Дону','(ростов[ -]на[ -]дону|ростове-на-дону)'),
 ('Волгоград','(волгоград[ае]?|волгоградск[а-я]+)'),
 ('Нижний Новгород','(нижний новгород|нижнем новгороде|нижегородск[а-я]+)'),
 ('Уфа','(\mуфа\M|\mуфе\M|уфимск[а-я]+)'),
 ('Пермь','(пермь|перми|пермск[а-я]+)'),
 ('Челябинск','(челябинск[ае]?|челябинск[а-я]+)'),
 ('Воронеж','(воронеж[ае]?|воронежск[а-я]+)')),
 hits AS (SELECT region FROM rules,text_input WHERE s ~* pattern)
 SELECT CASE WHEN s ~* '(по всей россии|во всех регионах россии|по всей рф|всероссийск[а-я]+)' THEN 'Россия / федеральный'
 WHEN (SELECT count(*) FROM hits)>1 THEN 'Несколько регионов'
 WHEN (SELECT count(*) FROM hits)=1 THEN (SELECT region FROM hits)
 ELSE 'Не определена' END FROM text_input
$$;
REVOKE ALL ON FUNCTION corpus.context_category(text,text,text),corpus.context_region(text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION corpus.context_category(text,text,text),corpus.context_region(text,text) TO oly_presentation_gate;
GRANT SELECT(url) ON corpus.documents TO oly_presentation_gate;
GRANT SELECT(origin) ON crawl.origins TO oly_presentation_gate;
CREATE FUNCTION corpus.search_context(p_ids bigint[])
RETURNS TABLE(document_id bigint,revision_id bigint,title text,description text,headings text,heading_profile text,snippet text,category text,region text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_ids IS NULL OR array_ndims(p_ids) IS DISTINCT FROM 1 OR cardinality(p_ids) NOT BETWEEN 1 AND 100 THEN RAISE EXCEPTION 'invalid presentation batch'; END IF;
 RETURN QUERY SELECT d.id,r.id,r.title::text,r.description::text,r.headings::text,r.heading_profile::text,r.snippet::text,
 corpus.context_category(r.title,r.description,r.headings),corpus.context_region(r.title,r.description)
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id AND d.published_revision_id=r.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE r.id=ANY(p_ids) AND r.indexed_at IS NOT NULL AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version;
END $$;
CREATE FUNCTION crawl.page_contexts(p_origin bigint)
RETURNS TABLE(url text,title text,category text,region text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT d.url::text,r.title::text,corpus.context_category(r.title,r.description,r.headings),corpus.context_region(r.title,r.description)
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.origin_id=p_origin AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY (d.url=o.origin||'/') DESC,d.id LIMIT 50
$$;
CREATE FUNCTION crawl.source_contexts(p_ids bigint[])
RETURNS TABLE(origin_id bigint,category text,region text,sample_count bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_ids IS NULL OR array_ndims(p_ids) IS DISTINCT FROM 1 OR cardinality(p_ids) NOT BETWEEN 1 AND 200 THEN RAISE EXCEPTION 'invalid context batch'; END IF;
 RETURN QUERY SELECT o.id,coalesce(x.topic,'Не определена'),coalesce(x.geo,'Не определена'),x.n
 FROM crawl.origins o CROSS JOIN LATERAL (
 WITH sample AS MATERIALIZED (SELECT * FROM crawl.page_contexts(o.id)),
 counts AS (SELECT s.category,count(*) AS n FROM sample s WHERE s.category<>'Не определена' GROUP BY s.category),
 leaders AS (SELECT c.category,c.n FROM counts c WHERE c.n=(SELECT max(z.n) FROM counts z))
 SELECT (SELECT CASE WHEN count(*)=1 THEN max(l.category) END FROM leaders l) AS topic,
 (SELECT CASE WHEN bool_or(s.region='Россия / федеральный') THEN 'Россия / федеральный'
  WHEN count(DISTINCT s.region)>1 THEN 'Несколько регионов' ELSE max(s.region) END FROM sample s WHERE s.region<>'Не определена') AS geo,
 (SELECT count(*) FROM sample) AS n
 ) x WHERE o.id=ANY(p_ids);
END $$;
REVOKE ALL ON FUNCTION corpus.search_context(bigint[]),crawl.page_contexts(bigint),crawl.source_contexts(bigint[]) FROM PUBLIC;
ALTER FUNCTION corpus.search_context(bigint[]) OWNER TO oly_presentation_gate;
ALTER FUNCTION crawl.page_contexts(bigint) OWNER TO oly_presentation_gate;
ALTER FUNCTION crawl.source_contexts(bigint[]) OWNER TO oly_presentation_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION corpus.search_context(bigint[]) TO oly_search'; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN EXECUTE 'GRANT EXECUTE ON FUNCTION crawl.page_contexts(bigint),crawl.source_contexts(bigint[]) TO oly_source_admin'; END IF;
END $$;
COMMIT;
