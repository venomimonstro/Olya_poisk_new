BEGIN;
CREATE FUNCTION crawl.list_blocked_hosts(p_after text)
RETURNS TABLE(host text,reason text,recorded_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT b.host,b.reason,b.recorded_at FROM crawl.blocked_hosts b
 WHERE octet_length(p_after)<=253 AND b.host COLLATE "C">p_after COLLATE "C"
 ORDER BY b.host COLLATE "C" LIMIT 100
$$;
REVOKE ALL ON FUNCTION crawl.list_blocked_hosts(text) FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN
 GRANT EXECUTE ON FUNCTION crawl.list_blocked_hosts(text) TO oly_source_admin;
 END IF;
END $$;

-- Bounded import of exact, operator-reviewed HOST decisions. Never infer
-- a host-wide decision from a URL-level restriction.
CREATE FUNCTION crawl.block_source_hosts(p_hosts text[],p_reason text) RETURNS bigint
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o record; n bigint:=0;
BEGIN
 IF p_hosts IS NULL OR array_ndims(p_hosts) IS DISTINCT FROM 1 OR cardinality(p_hosts) NOT BETWEEN 1 AND 500
 OR p_reason IS NULL OR octet_length(btrim(p_reason)) NOT BETWEEN 1 AND 1024
 OR EXISTS(SELECT 1 FROM unnest(p_hosts) h(v) WHERE v IS NULL OR octet_length(v)>253 OR v !~ '^[a-z0-9][a-z0-9.-]*[a-z0-9]$' OR position('.' IN v)=0)
 THEN RAISE EXCEPTION 'invalid host batch'; END IF;
 PERFORM pg_advisory_xact_lock(187823106,30);
 LOCK TABLE crawl.origins IN SHARE ROW EXCLUSIVE MODE;
 INSERT INTO crawl.blocked_hosts(host,reason)
 SELECT DISTINCT regexp_replace(v,'^www[.]',''),btrim(p_reason) FROM unnest(p_hosts) h(v)
 ON CONFLICT(host) DO NOTHING;
 FOR o IN SELECT id,policy_version,discovery_limit FROM crawl.origins
 WHERE (allowed OR index_approved) AND crawl.host_blocked(origin) ORDER BY id
 LOOP
  PERFORM crawl.set_source_policy(o.id,o.policy_version,false,o.discovery_limit,p_reason);
  n:=n+1;
 END LOOP;
 RETURN n;
END $$;
REVOKE ALL ON FUNCTION crawl.block_source_hosts(text[],text) FROM PUBLIC;
COMMIT;
