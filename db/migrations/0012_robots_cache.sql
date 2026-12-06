BEGIN;
-- Fixed-slot cache bounds persistent payload to 64 MiB (plus DB overhead).
-- Collisions cause a cache miss, never a cross-origin policy reuse.
CREATE TABLE crawl.robots_cache(
 slot integer PRIMARY KEY CHECK(slot BETWEEN 0 AND 4095),
 origin_id bigint NOT NULL REFERENCES crawl.origins(id) ON DELETE CASCADE,
 policy_version bigint NOT NULL CHECK(policy_version>0),
 status integer NOT NULL CHECK(status IN (200,404,410)),
 body bytea NOT NULL CHECK(octet_length(body)<=16384),
 expires_at timestamptz NOT NULL,
 CHECK(slot=origin_id%4096),
 CHECK(status=200 OR octet_length(body)=0)
);
COMMIT;
