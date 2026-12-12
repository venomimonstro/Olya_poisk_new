BEGIN;
DO $role$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_wordstat_runtime') THEN
 CREATE ROLE oly_wordstat_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
 END IF;
END
$role$;
GRANT USAGE ON SCHEMA wordstat TO oly_wordstat_runtime;
GRANT EXECUTE ON FUNCTION wordstat.observe(text),wordstat.report(text,integer) TO oly_wordstat_runtime;
-- Public terms reviewed by the project; no raw user query logs. Preserve
-- any previous operator enable/disable choices.
INSERT INTO wordstat.phrases(phrase) VALUES
 ('ремонт квартир'),('автосервис'),('поисковая система'),('погода'),('новости'),('купить квартиру'),('недвижимость'),('работа'),('вакансии'),('интернет магазин'),('ноутбук'),('смартфон'),('мебель'),('доставка'),('маркетинг'),('разработка сайтов'),('яндекс директ'),('seo'),('бмв'),('автомобиль'),('путешествия'),('гостиницы'),('рестораны'),('образование'),('курсы'),('спорт'),('фитнес'),('строительство'),('рецепты'),('искусственный интеллект'),('нейросеть'),('aionet'),('оля ai')
ON CONFLICT(phrase) DO NOTHING;
COMMIT;
