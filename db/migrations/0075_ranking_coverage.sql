BEGIN;
CREATE TABLE corpus.ranking_settings(singleton boolean PRIMARY KEY CHECK(singleton),title_weight double precision NOT NULL CHECK(title_weight BETWEEN 0 AND 10),url_weight double precision NOT NULL CHECK(url_weight BETWEEN 0 AND 10),snippet_weight double precision NOT NULL CHECK(snippet_weight BETWEEN 0 AND 10),intent_weight double precision NOT NULL CHECK(intent_weight BETWEEN 0 AND 10));
INSERT INTO corpus.ranking_settings VALUES(true,4,1.5,.4,3);
GRANT SELECT,UPDATE ON corpus.ranking_settings TO oly_presentation_gate;
CREATE FUNCTION corpus.set_ranking_settings(a double precision,b double precision,c double precision,d double precision) RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$ UPDATE corpus.ranking_settings SET title_weight=a,url_weight=b,snippet_weight=c,intent_weight=d WHERE singleton $$;
ALTER FUNCTION corpus.set_ranking_settings(double precision,double precision,double precision,double precision) OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.set_ranking_settings(double precision,double precision,double precision,double precision) FROM PUBLIC;
CREATE FUNCTION corpus.public_index_coverage() RETURNS TABLE(sites bigint,approved bigint,pages bigint) LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT (SELECT count(*) FROM crawl.origins),(SELECT count(*) FROM crawl.origins WHERE allowed AND index_approved),
 (SELECT count(*) FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id JOIN crawl.origins o ON o.id=d.origin_id WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version)
$$;
ALTER FUNCTION corpus.public_index_coverage() OWNER TO oly_presentation_gate;
REVOKE ALL ON FUNCTION corpus.public_index_coverage() FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_search') THEN EXECUTE 'GRANT SELECT ON corpus.ranking_settings TO oly_search';EXECUTE 'GRANT EXECUTE ON FUNCTION corpus.public_index_coverage() TO oly_search';END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_source_admin') THEN EXECUTE 'GRANT USAGE ON SCHEMA corpus TO oly_source_admin';EXECUTE 'GRANT SELECT ON corpus.ranking_settings TO oly_source_admin';EXECUTE 'GRANT EXECUTE ON FUNCTION corpus.set_ranking_settings(double precision,double precision,double precision,double precision) TO oly_source_admin';END IF;
END $$;
COMMIT;
