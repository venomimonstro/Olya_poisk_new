BEGIN;
-- Version 1 stores fixed-size evidence, never raw body, URL, or query.
CREATE TABLE crawl.page_prediction(
 job_id bigint PRIMARY KEY REFERENCES crawl.jobs(id) ON DELETE CASCADE,
 revision_id bigint NOT NULL CHECK(revision_id>0),
 origin_policy bigint NOT NULL CHECK(origin_policy>0),
 document_policy bigint NOT NULL CHECK(document_policy>0),
 kind text NOT NULL CHECK(kind IN ('unknown','article','product','service','local_business','organization')),
 observed_at timestamptz NOT NULL,
 samples smallint NOT NULL CHECK(samples BETWEEN 0 AND 64),
 hazard double precision NOT NULL CHECK(hazard BETWEEN 0 AND 1),
 full_count integer NOT NULL CHECK(full_count BETWEEN 0 AND 1000000),
 conditional_count integer NOT NULL CHECK(conditional_count BETWEEN 0 AND 1000000),
 proposed_seconds integer NOT NULL CHECK(proposed_seconds BETWEEN 86400 AND 10368000),
 baseline_seconds integer NOT NULL CHECK(baseline_seconds BETWEEN 86400 AND 10368000),
 applied boolean NOT NULL,
 modified_hint timestamptz,
 CHECK(samples<>0 OR hazard=0),
 CHECK(modified_hint IS NULL OR modified_hint<=observed_at)
);
CREATE INDEX page_prediction_age ON crawl.page_prediction(observed_at,job_id);
CREATE TABLE crawl.origin_prediction(
 origin_id bigint NOT NULL REFERENCES crawl.origins(id) ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('unknown','article','product','service','local_business','organization')),
 origin_policy bigint NOT NULL CHECK(origin_policy>0),
 observed_at timestamptz NOT NULL,
 samples smallint NOT NULL CHECK(samples BETWEEN 0 AND 64),
 hazard double precision NOT NULL CHECK(hazard BETWEEN 0 AND 1),
 template_hash bytea CHECK(octet_length(template_hash)=32),
 template_job bigint CHECK(template_job>0),
 template_matches smallint NOT NULL DEFAULT 0 CHECK(template_matches BETWEEN 0 AND 64),
 CHECK(samples<>0 OR hazard=0),
 CHECK((template_hash IS NULL)=(template_job IS NULL)),
 PRIMARY KEY(origin_id,kind)
);
REVOKE ALL ON crawl.page_prediction,crawl.origin_prediction FROM PUBLIC;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT SELECT,INSERT,UPDATE ON crawl.page_prediction,crawl.origin_prediction TO oly_crawl';
 END IF;
END $$;
COMMIT;
