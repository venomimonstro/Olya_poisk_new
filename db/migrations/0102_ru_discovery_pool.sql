BEGIN;
-- Separate candidate storage. No crawl origin, lease, permission, or
-- publication is created by this collector.
CREATE TABLE crawl.discovery_pool(
 host text PRIMARY KEY CHECK(octet_length(host)<=80 AND host COLLATE "C" ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.](ru|su|xn--p1ai)$'),
 first_seen timestamptz NOT NULL DEFAULT clock_timestamp(),
 last_seen timestamptz NOT NULL DEFAULT clock_timestamp(),
 ref_groups text[] NOT NULL CHECK(cardinality(ref_groups) BETWEEN 1 AND 3),
 preferred_origin text NOT NULL CHECK(octet_length(preferred_origin)<=96)
);
CREATE TABLE crawl.discovery_cursor(
 singleton boolean PRIMARY KEY CHECK(singleton),
 after_document bigint NOT NULL DEFAULT 0 CHECK(after_document>=0),
 collected bigint NOT NULL DEFAULT 0 CHECK(collected BETWEEN 0 AND 2000000),
 cycles bigint NOT NULL DEFAULT 0,
 last_run timestamptz
);
INSERT INTO crawl.discovery_cursor(singleton) VALUES(true);
REVOKE ALL ON crawl.discovery_pool,crawl.discovery_cursor FROM PUBLIC;
-- Normalize only observed ASCII DNS names. IDN names are stored as A-labels.
-- Do not invent a new apex URL from a third-level hosted blog.
CREATE FUNCTION crawl.ru_discovery_host(p_origin text) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $host$
 SELECT CASE WHEN p_origin COLLATE "C" ~ '^https?://(www[.])?[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.](ru|su|xn--p1ai)$'
 THEN regexp_replace(split_part(p_origin,'://',2),'^www[.]','') ELSE NULL END
$host$;
REVOKE ALL ON FUNCTION crawl.ru_discovery_host(text) FROM PUBLIC;
CREATE FUNCTION crawl.collect_ru_discovery(p_batch integer DEFAULT 250)
RETURNS TABLE(scanned bigint,added bigint,total bigint,cycles bigint)
LANGUAGE plpgsql SET search_path=pg_catalog AS $collect$
DECLARE st crawl.discovery_cursor%ROWTYPE; n bigint; last_id bigint; fresh bigint;
BEGIN
 IF p_batch IS NULL OR p_batch NOT BETWEEN 1 AND 500 THEN RAISE EXCEPTION 'invalid discovery batch'; END IF;
 IF NOT pg_try_advisory_xact_lock(187823106,102) THEN RAISE EXCEPTION 'discovery collector busy'; END IF;
 SELECT * INTO STRICT st FROM crawl.discovery_cursor WHERE singleton FOR UPDATE;
 -- Scan by primary key before filtering. Revisit observations in later
 -- cycles; this avoids skipping an older document whose revision changed.
 WITH window_rows AS MATERIALIZED (
  SELECT l.* FROM corpus.link_observations l WHERE l.document_id>st.after_document
  ORDER BY l.document_id LIMIT p_batch
 ), qualified AS MATERIALIZED (
  SELECT w.document_id,w.target_origins,crawl.ru_discovery_host(o.origin) AS source_group
  FROM window_rows w JOIN corpus.documents d ON d.id=w.document_id
  JOIN corpus.revisions r ON r.document_id=d.id AND r.id=w.revision_id
  JOIN crawl.origins o ON o.id=d.origin_id
  WHERE d.allowed AND NOT d.crawl_hidden AND d.latest_revision_id=r.id AND d.published_revision_id=r.id
  AND o.allowed AND o.index_approved AND NOT crawl.host_blocked(o.origin)
  AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
  AND r.indexed_at IS NOT NULL AND r.token_count>=100
  AND w.observed_at>statement_timestamp()-interval '30 days' AND w.observed_at<=statement_timestamp()
  AND crawl.ru_discovery_host(o.origin) IS NOT NULL
 ), links AS MATERIALIZED (
  SELECT crawl.ru_discovery_host(x.origin) AS host,x.origin,q.source_group
  FROM qualified q CROSS JOIN LATERAL jsonb_array_elements_text(q.target_origins) x(origin)
 ), grouped AS MATERIALIZED (
  SELECT l.host,min(l.origin) AS origin,(array_agg(DISTINCT l.source_group ORDER BY l.source_group))[1:3] AS refs
  FROM links l
  WHERE l.host IS NOT NULL AND l.host<>l.source_group
  AND NOT crawl.host_blocked(l.origin)
  AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||l.host,'http://'||l.host,'https://www.'||l.host,'http://www.'||l.host))
  GROUP BY l.host
 ), new_rows AS (
  INSERT INTO crawl.discovery_pool(host,preferred_origin,ref_groups)
  SELECT g.host,g.origin,g.refs FROM grouped g
  WHERE NOT EXISTS(SELECT 1 FROM crawl.discovery_pool p WHERE p.host=g.host)
  ORDER BY cardinality(g.refs) DESC,g.host LIMIT greatest(0,2000000-st.collected)
  ON CONFLICT(host) DO NOTHING RETURNING host
 ), refreshed AS (
  UPDATE crawl.discovery_pool p SET
   ref_groups=ARRAY(SELECT DISTINCT x FROM unnest(p.ref_groups||g.refs) u(x) ORDER BY x LIMIT 3),
   last_seen=statement_timestamp()
  FROM grouped g WHERE p.host=g.host
  AND (NOT g.refs<@p.ref_groups OR p.last_seen<statement_timestamp()-interval '1 day')
  RETURNING p.host
 )
 SELECT (SELECT count(*) FROM window_rows),(SELECT max(document_id) FROM window_rows),(SELECT count(*) FROM new_rows)
 INTO n,last_id,fresh;
 UPDATE crawl.discovery_cursor c SET after_document=coalesce(last_id,0),
 collected=c.collected+fresh,cycles=c.cycles+CASE WHEN n=0 THEN 1 ELSE 0 END,last_run=clock_timestamp()
 WHERE c.singleton RETURNING c.collected,c.cycles INTO total,cycles;
 scanned:=n;added:=fresh;RETURN NEXT;
END
$collect$;
REVOKE ALL ON FUNCTION crawl.collect_ru_discovery(integer) FROM PUBLIC;
-- The live view suppresses newly blocked or registered hosts without
-- treating historical links as proof of safety or independent ownership.
CREATE VIEW crawl.discovery_pending WITH (security_barrier=true) AS
 SELECT p.host,p.preferred_origin,p.first_seen,p.last_seen,cardinality(p.ref_groups) AS referral_groups
 FROM crawl.discovery_pool p
 WHERE NOT crawl.host_blocked(p.preferred_origin)
 AND NOT EXISTS(SELECT 1 FROM crawl.origins o WHERE o.origin IN ('https://'||p.host,'http://'||p.host,'https://www.'||p.host,'http://www.'||p.host));
REVOKE ALL ON crawl.discovery_pending FROM PUBLIC;
COMMIT;
