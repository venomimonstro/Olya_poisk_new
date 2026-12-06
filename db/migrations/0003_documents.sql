-- S5/S6: durable document revisions and ordered publication.
-- Apply through migration role. Runtime grants must be explicitly provisioned.
BEGIN;
CREATE SCHEMA corpus;
REVOKE ALL ON SCHEMA corpus FROM PUBLIC;
CREATE TABLE corpus.contents (
 hash bytea PRIMARY KEY CHECK(octet_length(hash)=32),
 codec text NOT NULL CHECK(codec='zstd'),
 raw_size integer NOT NULL CHECK(raw_size BETWEEN 1 AND 131072),
 payload bytea NOT NULL CHECK(octet_length(payload) BETWEEN 1 AND 135168)
);
CREATE TABLE corpus.documents (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 origin_id bigint NOT NULL REFERENCES crawl.origins(id),
 url text NOT NULL CHECK(octet_length(url) BETWEEN 8 AND 4096),
 url_hash bytea NOT NULL CHECK(octet_length(url_hash)=32),
 policy_version bigint NOT NULL DEFAULT 1 CHECK(policy_version>0),
 allowed boolean NOT NULL DEFAULT false,
 latest_revision_id bigint,
 published_revision_id bigint,
 UNIQUE(origin_id,url_hash),
 CHECK(allowed OR published_revision_id IS NULL)
);
CREATE TABLE corpus.revisions (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 document_id bigint NOT NULL REFERENCES corpus.documents(id),
 content_hash bytea NOT NULL REFERENCES corpus.contents(hash),
 revision_hash bytea NOT NULL CHECK(octet_length(revision_hash)=32),
 policy_version bigint NOT NULL CHECK(policy_version>0),
 origin_policy_version bigint NOT NULL CHECK(origin_policy_version>0),
 title text NOT NULL CHECK(octet_length(title)<=8192),
 description text NOT NULL CHECK(octet_length(description)<=8192),
 snippet text NOT NULL CHECK(octet_length(snippet)<=2048),
 created_at timestamptz NOT NULL DEFAULT now(),
 indexed_at timestamptz,
 UNIQUE(document_id,id)
);
CREATE INDEX revisions_content_idx ON corpus.revisions(content_hash);
ALTER TABLE corpus.documents ADD FOREIGN KEY(id,latest_revision_id) REFERENCES corpus.revisions(document_id,id);
ALTER TABLE corpus.documents ADD FOREIGN KEY(id,published_revision_id) REFERENCES corpus.revisions(document_id,id);
CREATE TABLE corpus.publication_clock(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 version bigint NOT NULL DEFAULT 0 CHECK(version>=0)
);
INSERT INTO corpus.publication_clock DEFAULT VALUES;
CREATE TABLE corpus.publication_events(
 version bigint PRIMARY KEY CHECK(version>0),
 document_id bigint NOT NULL REFERENCES corpus.documents(id),
 revision_id bigint,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Events are retained until consumers can replay or request a new snapshot.
-- No foreign key on event revision_id: obsolete revisions can be collected.
COMMIT;
