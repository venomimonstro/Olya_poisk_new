BEGIN;
CREATE TABLE workspace.properties (
 id uuid PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES workspace.projects(id),
 origin text NOT NULL CHECK(octet_length(origin) BETWEEN 9 AND 512),
 created_at timestamptz NOT NULL DEFAULT now(),
 verified_at timestamptz,
 verification_expires_at timestamptz,
 revoked_at timestamptz,
 UNIQUE(project_id,origin),
 UNIQUE(id,project_id),
 CHECK((verified_at IS NULL)=(verification_expires_at IS NULL))
);
CREATE TABLE workspace.property_challenges (
 id uuid PRIMARY KEY,
 property_id uuid NOT NULL,
 project_id uuid NOT NULL,
 account_id uuid NOT NULL REFERENCES identity.accounts(id),
 method text NOT NULL CHECK(method IN ('dns','file')),
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(property_id,project_id) REFERENCES workspace.properties(id,project_id),
 CHECK(expires_at>created_at)
);
CREATE INDEX property_challenges_expiry ON workspace.property_challenges(expires_at);
ALTER TABLE workspace.properties ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.properties FORCE ROW LEVEL SECURITY;
CREATE POLICY property_read_member ON workspace.properties FOR SELECT USING (
 EXISTS(SELECT 1 FROM workspace.memberships m WHERE m.project_id=properties.project_id
 AND m.account_id=nullif(current_setting('oly.account_id',true),'')::uuid AND m.revoked_at IS NULL)
);
ALTER TABLE workspace.property_challenges ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.property_challenges FORCE ROW LEVEL SECURITY;
-- No public runtime policy for challenge digests or verification mutations.
-- A dedicated verification service must revalidate current account, membership,
-- method, expiry and scope; consume the challenge and confirm ownership atomically.
-- Do not grant the service broad BYPASSRLS to circumvent this unfinished policy.
COMMIT;
