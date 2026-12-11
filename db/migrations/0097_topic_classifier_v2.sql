BEGIN;
-- Normalize once per field, using explicit alphabet rather than locale word
-- boundaries. All rules start on a token boundary. Prefixes are intentional
-- inflection stems, not arbitrary substrings. Generic commerce is weaker.
CREATE FUNCTION corpus.topic_normalize(p_text text) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $topic$
 SELECT ' '||regexp_replace(translate(coalesce(p_text,''),'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯЁёABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеежзийклмнопрстуфхцчшщъыьэюяееabcdefghijklmnopqrstuvwxyz') COLLATE "C",'[^абвгдежзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz0123456789]+',' ','g')||' '
$topic$;
REVOKE ALL ON FUNCTION corpus.topic_normalize(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION corpus.topic_normalize(text) TO oly_presentation_gate;
CREATE OR REPLACE FUNCTION corpus.context_category(p_title text,p_description text,p_headings text)
RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $category$
 WITH normalized AS MATERIALIZED (
 SELECT corpus.topic_normalize(p_title) AS t,corpus.topic_normalize(p_description) AS d,corpus.topic_normalize(p_headings) AS h
 ), rules(category,strength,pattern) AS (VALUES
 ('Авто и мото',2,' (автомобил|автосервис|автозапчаст|автодилер|автоновост|авторемонт|мотоцикл|шиномонтаж|ремонт двигател|запчасти для авто)'),
 ('Авто и мото',1,' (bmw( |$)|mercedes( |$)|toyota( |$)|volkswagen( |$)|hyundai( |$)|lada( |$)|лада( |$)|dodge ram( |$))'),
 ('Недвижимость',2,' (недвижимост|ипотек|жилой комплекс|риелтор|новостро|аренда квартир|продажа квартир|купить квартиру)'),
 ('Здоровье',2,' (медицин|стоматолог|клиник|врач( |$)|врачи( |$)|аптек|поликлиник|заболевани|медцентр)'),
 ('Образование',2,' (университет|школа( |$)|школе( |$)|репетитор|детский сад|образовани|учебный центр)'),
 ('Строительство и ремонт',2,' (строительств|стройматериал|ремонт квартир|ремонт домов|кровл|сантехник|фасад|пластиковые двери|пластиковые окна|демонтаж металлоконструкц)'),
 ('ИТ и связь',2,' (программирован|разработка сайт|разработка по( |$)|хостинг|программное обеспечени|кибербезопас|телеком|интернет маркетинг|вебмастер|wordpress( |$)|кодинг( |$)|программы для|встраиваемых систем|ремонт телефонов|ремонт ноутбуков|ремонт планшетов|компьютер)'),
 ('Электроника и техника',2,' (электроник|гаджет|радиолюбител|радиоламп|схемотехник|ламповые усилител|звуковое оборудование|музыкальное оборудование|стереозвук|виниловые проигрывател|спутниковые ресивер|телевизор|видеооборудован|lcd монитор|аудиоадаптер|паяльщик|умный дом)'),
 ('Финансы',2,' (банковск|кредит|вклад( |$)|вклады( |$)|страховани|инвестиц|бухгалтер)'),
 ('Путешествия',2,' (туризм|туристическ|гостиниц|отель( |$)|отели( |$)|авиабилет|путешеств)'),
 ('Спорт',2,' (спортивн|футбол|хоккей|тренировк|фитнес|плавани|теннис)'),
 ('Еда и рестораны',2,' (ресторан|кафе( |$)|кулинар|рецепт|доставка еды|продукты питан|шоколад|курица( |$)|кондитер|мельничный комбинат)'),
 ('Красота',2,' (салон красоты|косметолог|маникюр|парикмахер|косметик)'),
 ('Работа',2,' (ваканси|трудоустройств|поиск работы|резюме( |$)|рекрутинг)'),
 ('Промышленность',2,' (промышленност|станкостроени|металлообработк|алмазный инструмент|алмазные головки|промышленное оборудовани|производство метал)'),
 ('Дом и сад',2,' (садовод|огород|ландшафтный дизайн|садовые растени|мебель|предметы интерьера)'),
 ('Животные',2,' (ветеринар|питомник собак|питомник кошек|корм для собак|корм для кошек)'),
 ('Культура и досуг',2,' (театр( |$)|музей|выставка|концерт|художественная галерея|литературный клуб)'),
 ('Одежда и обувь',2,' (одежд|обувь|полукомбинезон|плать[ея]|куртк)'),
 ('Торговля',1,' (интернет магазин|оптовая торговля|розничная торговля|маркетплейс|каталог товаров)'),
 ('СМИ',1,' (новостное издани|информационное агентство|газета( |$)|новости россии|средства массовой информации|телерадиокомпани)')
 ), evidence AS (
 SELECT category,
 max(CASE WHEN t COLLATE "C" ~ pattern THEN strength ELSE 0 END)*8+
 max(CASE WHEN d COLLATE "C" ~ pattern THEN strength ELSE 0 END)*3+
 max(CASE WHEN h COLLATE "C" ~ pattern THEN strength ELSE 0 END) AS score
 FROM rules CROSS JOIN normalized GROUP BY category
 ), leaders AS (SELECT category,score FROM evidence WHERE score>0 ORDER BY score DESC,category LIMIT 2),
 ranked AS (SELECT category,score,row_number() OVER(ORDER BY score DESC,category) AS pos,lead(score,1,0) OVER(ORDER BY score DESC,category) AS runner_up FROM leaders)
 SELECT coalesce((SELECT category FROM ranked WHERE pos=1 AND score>=3 AND score-runner_up>=2 ORDER BY score DESC,category LIMIT 1),'Не определена')
$category$;
COMMIT;
