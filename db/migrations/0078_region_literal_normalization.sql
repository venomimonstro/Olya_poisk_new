BEGIN;
CREATE OR REPLACE FUNCTION corpus.context_region(p_title text,p_description text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $region$
 WITH folded AS (
 SELECT translate(coalesce(p_title,'')||' '||coalesce(p_description,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') AS s
 ), normalized AS (
 SELECT ' '||array_to_string(array_remove(string_to_array(translate(s, '.,;:!?()[]{}<>/|+-–—«»„“”"'||chr(39)||chr(9)||chr(10)||chr(13)||chr(160),repeat(' ',40)), ' '),''),' ')||' ' AS s FROM folded
 ), rules(region,aliases) AS (VALUES
 ('Москва',ARRAY['москва','москве','москвы','москву','москвой','moscow','московский','московская','московской']),
 ('Санкт-Петербург',ARRAY['санкт петербург','санкт петербурге','петербург','петербурге','петербурга','спб']),
 ('Казань',ARRAY['казань','казани','казанский']),
 ('Екатеринбург',ARRAY['екатеринбург','екатеринбурге','екатеринбурга']),
 ('Новосибирск',ARRAY['новосибирск','новосибирске','новосибирска']),
 ('Краснодар',ARRAY['краснодар','краснодаре','краснодара']),
 ('Самара',ARRAY['самара','самаре','самары']),
 ('Ростов-на-Дону',ARRAY['ростов на дону','ростове на дону']),
 ('Волгоград',ARRAY['волгоград','волгограде','волгограда']),
 ('Нижний Новгород',ARRAY['нижний новгород','нижнем новгороде','нижнего новгорода']),
 ('Уфа',ARRAY['уфа','уфе','уфы']),
 ('Пермь',ARRAY['пермь','перми']),
 ('Челябинск',ARRAY['челябинск','челябинске','челябинска']),
 ('Воронеж',ARRAY['воронеж','воронеже','воронежа'])
 ), hits AS (
 SELECT region FROM rules CROSS JOIN normalized
 WHERE EXISTS(SELECT 1 FROM unnest(aliases) AS alias(word) WHERE strpos(s,' '||word||' ')>0)
 )
 SELECT CASE WHEN strpos(s,' по всей россии ')>0 OR strpos(s,' во всех регионах россии ')>0 OR strpos(s,' по всей рф ')>0 THEN 'Россия / федеральный'
 WHEN (SELECT count(*) FROM hits)>1 THEN 'Несколько регионов'
 WHEN (SELECT count(*) FROM hits)=1 THEN (SELECT region FROM hits)
 ELSE 'Не определена' END FROM normalized
$region$;
COMMIT;
