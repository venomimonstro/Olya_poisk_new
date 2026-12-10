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
