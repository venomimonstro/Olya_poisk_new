-- Dedicated trusted auth runtime. Never grant this role to public web,
-- crawler, metrics, or commercial search services.
BEGIN;
CREATE ROLE oly_identity NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA identity TO oly_identity;
GRANT SELECT ON identity.accounts,identity.login_budget,identity.login_addresses,identity.login_challenges,identity.sessions TO oly_identity;
GRANT INSERT(id,email,verified_at),UPDATE(verified_at) ON identity.accounts TO oly_identity;
GRANT UPDATE(budget_day,used) ON identity.login_budget TO oly_identity;
GRANT INSERT(email,last_issued_at,budget_day,issued),UPDATE(last_issued_at,budget_day,issued) ON identity.login_addresses TO oly_identity;
GRANT INSERT(id,email,digest,expires_at),UPDATE(attempts,consumed_at) ON identity.login_challenges TO oly_identity;
GRANT INSERT(digest,account_id,expires_at),UPDATE(last_seen_at,revoked_at) ON identity.sessions TO oly_identity;
GRANT SELECT ON identity.security_events TO oly_identity;
COMMIT;
