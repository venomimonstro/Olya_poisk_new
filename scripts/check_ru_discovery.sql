\set ON_ERROR_STOP on
DO $test$
DECLARE v record;
BEGIN
 FOR v IN SELECT * FROM (VALUES
 ('https://example.ru','example.ru'),('http://www.example.ru','example.ru'),
 ('https://xn--e1afmkfd.xn--p1ai','xn--e1afmkfd.xn--p1ai'),('https://example.su','example.su'),
 ('https://example.ru.evil.com',NULL),('https://sub.example.ru',NULL),('https://example.ru/path',NULL),
 ('https://example.ru:443',NULL),('https://-example.ru',NULL),('https://example-.ru',NULL),
 ('https://example.com',NULL),('https://127.0.0.1',NULL),('https://foo@bar.ru',NULL)
 ) AS cases(origin,expected) LOOP
 IF crawl.ru_discovery_host(v.origin) IS DISTINCT FROM v.expected THEN RAISE EXCEPTION 'discovery domain boundary regression: %',v.origin; END IF;
 END LOOP;
END
$test$;
