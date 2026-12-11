BEGIN;
-- Explicit, authenticated source operator may add bounded local host
-- decisions through a narrow function; no table-write grants to runtime.
CREATE FUNCTION crawl.operator_block_hosts(p_hosts text[],p_reason text)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_hosts IS NULL OR cardinality(p_hosts) NOT BETWEEN 1 AND 50 THEN
  RAISE EXCEPTION 'invalid host batch';
 END IF;
 RETURN crawl.block_source_hosts(p_hosts,p_reason);
END $$;
REVOKE ALL ON FUNCTION crawl.operator_block_hosts(text[],text) FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
  GRANT EXECUTE ON FUNCTION crawl.operator_block_hosts(text[],text) TO oly_source_admin;
 END IF;
END $$;
-- Local precaution from operator-provided 2026-12-11 index audit.
-- Not a registry decision or proof that the entire website is illegal.
SELECT crawl.block_source_host('navigatorsamara.ru',
 'Локальный карантин: в аудите индекса 11.12.2026 обнаружено предложение запрещённых веществ; требуется проверка владельца и содержимого.');
COMMIT;
