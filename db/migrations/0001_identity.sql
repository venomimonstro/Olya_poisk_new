-- Run only through a separately authorized migration role.
-- Runtime roles and grants are installed separately; never grant ownership to applications.
BEGIN;
CREATE SCHEMA identity;
CREATE SCHEMA workspace;
REVOKE ALL ON SCHEMA identity, workspace FROM PUBLIC;
CREATE TABLE identity.accounts (
 id uuid PRIMARY KEY,
 email text NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254 AND email=lower(email)),
 verified_at timestamptz,
 disabled_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE workspace.projects (
 id uuid PRIMARY KEY,
 name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE workspace.memberships (
 account_id uuid NOT NULL REFERENCES identity.accounts(id),
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 role text NOT NULL CHECK(role IN ('owner','seo','analyst','developer','finance','viewer')),
 revoked_at timestamptz,
 PRIMARY KEY(account_id,project_id)
);
CREATE INDEX memberships_project_idx ON workspace.memberships(project_id,account_id);
ALTER TABLE workspace.memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY membership_read_self ON workspace.memberships FOR SELECT
 USING (account_id = nullif(current_setting('oly.account_id',true),'')::uuid AND revoked_at IS NULL);
ALTER TABLE workspace.projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.projects FORCE ROW LEVEL SECURITY;
CREATE POLICY project_read_member ON workspace.projects FOR SELECT USING (
 EXISTS (SELECT 1 FROM workspace.memberships m WHERE m.project_id=projects.id AND m.account_id=nullif(current_setting('oly.account_id',true),'')::uuid AND m.revoked_at IS NULL)
);
-- No runtime write policy: privileged membership mutation needs a reviewed
-- transaction contract (including last-owner protection) in S2.
COMMIT;
