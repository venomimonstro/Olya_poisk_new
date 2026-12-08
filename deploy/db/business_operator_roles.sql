-- Provision after migration 0055. Separate operator, paid API and public read credentials.
BEGIN;
CREATE ROLE oly_business_public NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA business TO oly_business_public;
GRANT SELECT ON business.public_branches TO oly_business_public;
CREATE ROLE oly_business_operator NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA business TO oly_business_operator;
GRANT SELECT ON business.sources,business.organizations,business.branches,business.operator_audit TO oly_business_operator;
-- Trusted offline importer; source lock privilege cannot approve a source.
GRANT UPDATE(label) ON business.sources TO oly_business_operator;
GRANT INSERT(source_id,external_id,name,website,host,category,cms,observed_at),UPDATE(name,website,host,category,cms,observed_at) ON business.organizations TO oly_business_operator;
GRANT INSERT(organization_id,source_id,external_id,region,address,latitude,longitude,observed_at),UPDATE(region,address,latitude,longitude,observed_at) ON business.branches TO oly_business_operator;
GRANT USAGE ON SEQUENCE business.organizations_id_seq,business.branches_id_seq TO oly_business_operator;
GRANT EXECUTE ON FUNCTION business.register_source(text,text),business.review_source(bigint,boolean,integer,text),business.hide_branch(bigint,bigint,text) TO oly_business_operator;
COMMIT;
