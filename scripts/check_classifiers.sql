SELECT current_setting('server_encoding') AS encoding, current_setting('client_encoding') AS client_encoding;
SELECT encode(convert_to('Москва','UTF8'),'hex') AS moscow_utf8;
SELECT corpus.context_region('Москва','') AS direct_moscow, corpus.context_region('МОСКВА','') AS uppercase_moscow;
SELECT corpus.context_category('BMW X5 — автомобиль','Обзор модели','') AS category,
 corpus.context_region('Автосервис в Москве','') AS region,
 corpus.context_region('Автосервис','') AS unknown_region;
DO $verify$
BEGIN
 IF corpus.context_category('BMW X5 — автомобиль','Обзор модели','') IS DISTINCT FROM 'Авто и мото' THEN RAISE EXCEPTION 'category classifier smoke check failed'; END IF;
 IF corpus.context_region('Автосервис в Москве','') IS DISTINCT FROM 'Москва' THEN RAISE EXCEPTION 'Moscow classifier smoke check failed'; END IF;
 IF corpus.context_region('АВТОСЕРВИС В МОСКВЕ','') IS DISTINCT FROM 'Москва' THEN RAISE EXCEPTION 'uppercase Moscow classifier smoke check failed'; END IF;
 IF corpus.context_region('Автосервис','') IS DISTINCT FROM 'Не определена' THEN RAISE EXCEPTION 'unknown region classifier smoke check failed'; END IF;
 IF corpus.context_region('Москва и Казань','') IS DISTINCT FROM 'Несколько регионов' THEN RAISE EXCEPTION 'multiple regions smoke check failed'; END IF;
 IF corpus.context_region('Доставка по всей России','') IS DISTINCT FROM 'Россия / федеральный' THEN RAISE EXCEPTION 'national coverage smoke check failed'; END IF;
 IF corpus.context_region('Автосервис (Москва), Россия','') IS DISTINCT FROM 'Москва' THEN RAISE EXCEPTION 'punctuation smoke check failed'; END IF;
END
$verify$;

-- R17: representative fixtures from actual audit; no live site requests.
DO $topic_check$
DECLARE v record; actual text;
BEGIN
 FOR v IN SELECT * FROM (VALUES
 ('Купить молочный шоколад на кокосовом молоке с проростками гречихи','Цена от производителя','','Еда и рестораны'),
 ('Music Angel - Ламповые усилители','','','Электроника и техника'),
 ('Ремонт телефонов, планшетов и ноутбуков в СПб','','','ИТ и связь'),
 ('Мир электроники','','','Электроника и техника'),
 ('ID Solution разработка встраиваемых систем и ПО для промышленности','','','Не определена'),
 ('Алмазный инструмент - АЛМАЗНЫЕ ГОЛОВКИ ДЛЯ СЕРЬЕЗНЫХ ДЕЛ','','','Промышленность'),
 ('BMW X5 — автомобиль','Обзор модели','','Авто и мото'),
 ('Клубный автосервис Dodge Ram','','','Авто и мото'),
 ('Ремонт квартир в Москве','','','Строительство и ремонт'),
 ('Стоматологическая клиника в Москве','','','Здоровье'),
 ('Детские полукомбинезоны – купить в интернет-магазине','','','Одежда и обувь'),
 ('Купить шоколад в интернет-магазине','','','Еда и рестораны'),
 ('Главная страница','','Контакты | Новости | Каталог','Не определена'),
 ('Шоколада','','','Еда и рестораны'),
 ('BMW X5','','','Авто и мото'),
 ('Музыка и концерты','','','Культура и досуг'),
 ('Школа и стоматологическая клиника','','','Не определена')
 ) AS examples(title,description,headings,expected) LOOP
  actual:=corpus.context_category(v.title,v.description,v.headings);
  IF actual IS DISTINCT FROM v.expected THEN
   RAISE EXCEPTION 'topic regression: % expected %, got %',v.title,v.expected,actual;
  END IF;
 END LOOP;
END
$topic_check$;

-- Encoding regression: exact UTF-8 bytes must survive under SQL_ASCII too.
DO $encoding_check$
BEGIN
 IF corpus.topic_normalize('ШОКОЛАДА — Ёлка, BMW_X5') IS DISTINCT FROM ' шоколада елка bmw x5 ' THEN RAISE EXCEPTION 'topic normalization encoding regression'; END IF;
 IF corpus.context_category('КУПИТЬ ШОКОЛАДА','', '') IS DISTINCT FROM 'Еда и рестораны' THEN RAISE EXCEPTION 'uppercase Cyrillic classification regression'; END IF;
 IF corpus.context_category('Платья','', '') IS DISTINCT FROM 'Одежда и обувь' THEN RAISE EXCEPTION 'Cyrillic alternation regression'; END IF;
 IF corpus.context_category('Лада','', '') IS DISTINCT FROM 'Авто и мото' THEN RAISE EXCEPTION 'standalone brand regression'; END IF;
 IF corpus.context_category('Наслада','', '') IS DISTINCT FROM 'Не определена' THEN RAISE EXCEPTION 'substring boundary regression'; END IF;
END
$encoding_check$;

DO $coverage$
DECLARE v record;
BEGIN
 FOR v IN SELECT * FROM (VALUES
 ('Замена радиаторов отопления в квартире и частном доме','Строительство и ремонт'),
 ('Купить песок стальной СП 17 недорого','Промышленность'),
 ('Курьерский пакет 300*400 мм','Промышленность'),
 ('Модель кухни эконом-класса - Солнышко','Дом и сад'),
 ('Восточный Саян, описание горной системы','Путешествия'),
 ('Каталог видеонаблюдения','Электроника и техника'),
 ('Дизайнерский шаблон для Joomla 1.7','ИТ и связь'),
 ('Бюллетень инновационных технологий Научный журнал','Образование'),
 ('Колеса для бронированных автомобилей','Авто и мото'),
 ('Главная','Не определена'),
 ('Обратная связь','Не определена')
 ) AS x(title,expected) LOOP
 IF corpus.context_category(v.title,'','') IS DISTINCT FROM v.expected THEN
 RAISE EXCEPTION 'expanded topic regression: %',v.title;
 END IF;
 END LOOP;
END
$coverage$;
