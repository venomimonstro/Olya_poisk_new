BEGIN;
CREATE TABLE corpus.index_outbox (
 revision_id bigint PRIMARY KEY REFERENCES corpus.revisions(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 due_at timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 10),
 lease_token uuid,
 lease_until timestamptz,
 CHECK((lease_token IS NULL)=(lease_until IS NULL))
);
CREATE INDEX index_outbox_due ON corpus.index_outbox(due_at,revision_id);
-- Backfill unindexed existing revisions. The writer must also reconcile any
-- indexed-but-not-published revisions from earlier interrupted implementations.
INSERT INTO corpus.index_outbox(revision_id)
 SELECT id FROM corpus.revisions WHERE indexed_at IS NULL
 ON CONFLICT(revision_id) DO NOTHING;
COMMIT;
