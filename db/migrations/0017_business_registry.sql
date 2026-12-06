BEGIN;
CREATE SCHEMA business;
REVOKE ALL ON SCHEMA business FROM PUBLIC;
CREATE TABLE business.sources(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 label text NOT NULL CHECK(octet_length(label) BETWEEN 1 AND 160),
 rights_reference text NOT NULL CHECK(octet_length(rights_reference) BETWEEN 1 AND 1024),
 approved boolean NOT NULL DEFAULT false,
 approved_until timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Identity is source-scoped. No inferred merges between unrelated companies.
CREATE TABLE business.organizations(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 source_id bigint NOT NULL REFERENCES business.sources(id),
 external_id text NOT NULL CHECK(external_id~'^[a-zA-Z0-9._-]{1,80}$'),
 name text NOT NULL CHECK(octet_length(name) BETWEEN 1 AND 320),
 website text NOT NULL DEFAULT '' CHECK(octet_length(website)<=4096),
 host text NOT NULL DEFAULT '' CHECK(octet_length(host)<=253),
 category text NOT NULL CHECK(category~'^[a-z0-9_-]{1,64}$'),
 cms text NOT NULL DEFAULT '' CHECK(cms~'^[a-z0-9_-]{0,64}$'),
 observed_at timestamptz NOT NULL,
 active boolean NOT NULL DEFAULT true,
 UNIQUE(source_id,external_id),
 UNIQUE(id,source_id),
 search_vector tsvector GENERATED ALWAYS AS (to_tsvector('russian'::regconfig,name)) STORED
);
CREATE INDEX business_org_text ON business.organizations USING gin(search_vector);
CREATE INDEX business_org_category ON business.organizations(category,id) WHERE active;
CREATE INDEX business_org_cms ON business.organizations(cms,id) WHERE active;
CREATE INDEX business_org_host ON business.organizations(host,id) WHERE active;
CREATE TABLE business.branches(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 organization_id bigint NOT NULL,
 source_id bigint NOT NULL,
 external_id text NOT NULL CHECK(external_id~'^[a-zA-Z0-9._-]{1,80}$'),
 region text NOT NULL CHECK(region~'^[a-z0-9_-]{1,64}$'),
 address text NOT NULL DEFAULT '' CHECK(octet_length(address)<=512),
 latitude double precision CHECK(latitude BETWEEN -90 AND 90),
 longitude double precision CHECK(longitude BETWEEN -180 AND 180),
 observed_at timestamptz NOT NULL,
 active boolean NOT NULL DEFAULT true,
 FOREIGN KEY(organization_id,source_id) REFERENCES business.organizations(id,source_id),
 UNIQUE(source_id,external_id),
 CHECK((latitude IS NULL)=(longitude IS NULL))
);
CREATE INDEX business_branch_region ON business.branches(region,organization_id,id) WHERE active;
CREATE INDEX business_branch_org ON business.branches(organization_id,id) WHERE active;
COMMIT;
