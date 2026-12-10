BEGIN;
CREATE FUNCTION corpus.geo_normalize(p_text text) RETURNS text
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $normalize$
DECLARE v text:=coalesce(p_text,''); ups text[]:=ARRAY['А','Б','В','Г','Д','Е','Ё','Ж','З','И','Й','К','Л','М','Н','О','П','Р','С','Т','У','Ф','Х','Ц','Ч','Ш','Щ','Ъ','Ы','Ь','Э','Ю','Я','A','B','C','D','E','F','G','H','I','J','K','L','M','N','O','P','Q','R','S','T','U','V','W','X','Y','Z']; lows text[]:=ARRAY['а','б','в','г','д','е','ё','ж','з','и','й','к','л','м','н','о','п','р','с','т','у','ф','х','ц','ч','ш','щ','ъ','ы','ь','э','ю','я','a','b','c','d','e','f','g','h','i','j','k','l','m','n','o','p','q','r','s','t','u','v','w','x','y','z']; i integer; sep text;
BEGIN
 FOR i IN 1..cardinality(ups) LOOP v:=replace(v,ups[i],lows[i]); END LOOP;
 FOREACH sep IN ARRAY ARRAY['.',',',';',':','!','?','(',')','[',']','{','}','<','>','/','|','+','-','–','—','«','»','„','“','”','"','''']||ARRAY[chr(9),chr(10),chr(13)] LOOP v:=replace(v,sep,' '); END LOOP;
 RETURN ' '||array_to_string(array_remove(string_to_array(v,' '),''),' ')||' ';
END
$normalize$;
REVOKE ALL ON FUNCTION corpus.geo_normalize(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION corpus.geo_normalize(text) TO oly_presentation_gate;
CREATE OR REPLACE FUNCTION corpus.context_region(p_title text,p_description text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $region$
 WITH normalized AS (SELECT corpus.geo_normalize(coalesce(p_title,'')||' '||coalesce(p_description,'')) AS s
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
