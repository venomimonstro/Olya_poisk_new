BEGIN;
CREATE ROLE oly_identity_retention NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA identity TO oly_identity_retention;
GRANT SELECT,DELETE ON identity.login_challenges,identity.login_addresses,identity.sessions TO oly_identity_retention;
-- FOR UPDATE requires UPDATE privilege; no account or credential minting grant.
GRANT UPDATE(consumed_at) ON identity.login_challenges TO oly_identity_retention;
GRANT UPDATE(last_issued_at) ON identity.login_addresses TO oly_identity_retention;
GRANT UPDATE(revoked_at) ON identity.sessions TO oly_identity_retention;
GRANT USAGE ON SCHEMA workspace TO oly_identity_retention;
GRANT EXECUTE ON FUNCTION workspace.prune_team() TO oly_identity_retention;
GRANT SELECT,DELETE ON identity.security_events TO oly_identity_retention;
GRANT EXECUTE ON FUNCTION workspace.prune_sync() TO oly_identity_retention;
COMMIT;
