BEGIN;
CREATE OR REPLACE FUNCTION corpus.context_category(p_title text,p_description text,p_headings text)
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
 (CASE WHEN translate(coalesce(p_title,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ pattern THEN 4 ELSE 0 END)+
 (CASE WHEN translate(coalesce(p_description,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ pattern THEN 2 ELSE 0 END)+
 (CASE WHEN translate(coalesce(p_headings,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ pattern THEN 1 ELSE 0 END) AS score
 FROM rules
 ), ranked AS (SELECT category,score,rank() OVER(ORDER BY score DESC) AS pos FROM scores)
 SELECT CASE WHEN count(*)=1 AND max(score)>=2 THEN max(category) ELSE 'Не определена' END FROM ranked WHERE pos=1
$$;
CREATE OR REPLACE FUNCTION corpus.context_region(p_title text,p_description text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 WITH text_input AS (SELECT translate(coalesce(p_title,'')||' '||coalesce(p_description,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') AS s),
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
 hits AS (SELECT region FROM rules,text_input WHERE s ~ pattern)
 SELECT CASE WHEN s ~ '(по всей россии|во всех регионах россии|по всей рф|всероссийск[а-я]+)' THEN 'Россия / федеральный'
 WHEN (SELECT count(*) FROM hits)>1 THEN 'Несколько регионов'
 WHEN (SELECT count(*) FROM hits)=1 THEN (SELECT region FROM hits)
 ELSE 'Не определена' END FROM text_input
$$;
COMMIT;
