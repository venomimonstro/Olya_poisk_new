// Package publication holds publication transaction contracts and the
// authoritative read-side registry. Manticore is a derived index only.
package publication

// Lock order for all policy/publish transactions: origin, document, clock.
// Run these as separate statements inside a short READ COMMITTED transaction.
// Bulk origin revocation must revoke all affected documents or publish an
// origin-level deny barrier before acknowledging completion.
const LockOriginSQL = "SELECT id,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE"
const LockDocumentSQL = "SELECT id,allowed,policy_version,latest_revision_id,published_revision_id FROM corpus.documents WHERE id=$1 AND origin_id=$2 FOR UPDATE"

// Writer must mark indexed_at only after verifying the actual immutable
// Manticore record. Lock origin and document first. Require one returned row.
const PublishSQL = `
WITH changed AS (
 UPDATE corpus.documents d SET published_revision_id=r.id
 FROM corpus.revisions r,crawl.origins o
 WHERE d.id=$1 AND r.id=$2 AND r.document_id=d.id AND r.indexed_at IS NOT NULL
 AND d.latest_revision_id=r.id AND d.allowed AND NOT d.crawl_hidden AND d.policy_version=r.policy_version
 AND o.id=d.origin_id AND o.allowed AND o.index_approved AND o.policy_version=r.origin_policy_version
 AND d.published_revision_id IS DISTINCT FROM r.id
 RETURNING d.id,d.published_revision_id
), tick AS (
 UPDATE corpus.publication_clock SET version=version+1
 WHERE singleton AND EXISTS(SELECT 1 FROM changed) RETURNING version
)
INSERT INTO corpus.publication_events(version,document_id,revision_id)
SELECT tick.version,changed.id,changed.published_revision_id FROM changed CROSS JOIN tick
RETURNING version
`

// A revoke increments policy_version even if no revision was published.
// Caller holds the same locks. Re-admission requires explicit policy and new revision.
const RevokeSQL = `
WITH changed AS (
 UPDATE corpus.documents SET allowed=false,published_revision_id=NULL,
 policy_version=policy_version+1 WHERE id=$1 AND allowed RETURNING id
), tick AS (
 UPDATE corpus.publication_clock SET version=version+1
 WHERE singleton AND EXISTS(SELECT 1 FROM changed) RETURNING version
)
INSERT INTO corpus.publication_events(version,document_id,revision_id)
SELECT tick.version,changed.id,NULL FROM changed CROSS JOIN tick
RETURNING version
`
