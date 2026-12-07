package indexwriter

import (
 "context"
 "database/sql"
 "errors"

 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
)

// ReconcilePostgres is read-only even in repair mode. Its database role must
// not have any authority to change publication or corpus state.
type ReconcilePostgres struct{DB *sql.DB;Codec contentcodec.Codec}

// Keep this predicate identical in listing and reloading. In particular
// an older published revision need not equal the current latest revision.
const visibleRevision=`d.published_revision_id=r.id AND r.indexed_at IS NOT NULL
 AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND d.policy_version=r.policy_version AND o.policy_version=r.origin_policy_version`
const obsoleteRevision=`d.latest_revision_id>r.id AND d.published_revision_id IS DISTINCT FROM r.id
 AND NOT EXISTS(SELECT 1 FROM corpus.index_outbox q WHERE q.revision_id=r.id AND q.lease_until>clock_timestamp())`

func(p ReconcilePostgres) ReconcileCandidates(ctx context.Context,after int64,limit int)([]ReconcileCandidate,error){
 if p.DB==nil||after<0||limit<1||limit>50{return nil,errors.New("invalid reconciliation page")}
 rows,e:=p.DB.QueryContext(ctx,`SELECT r.id,d.id,encode(r.revision_hash,'hex'),coalesce(`+visibleRevision+`,false)
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id JOIN crawl.origins o ON o.id=d.origin_id
 WHERE r.id>$1 AND ((`+visibleRevision+`) OR (`+obsoleteRevision+`)) ORDER BY r.id LIMIT $2`,after,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]ReconcileCandidate,0,limit)
 for rows.Next(){var r ReconcileCandidate;if e=rows.Scan(&r.RevisionID,&r.DocumentID,&r.Digest,&r.Published);e!=nil{return nil,e};out=append(out,r)}
 return out,rows.Err()
}
func(p ReconcilePostgres) ReloadPublished(ctx context.Context,r ReconcileCandidate)(Record,error){
 if p.DB==nil||p.Codec==nil||!r.Published{return Record{},errors.New("invalid published reload")}
 var j Job
 e:=p.DB.QueryRowContext(ctx,`SELECT r.id,d.id,o.id,d.url,r.title,r.snippet,r.headings,r.content_hash,r.revision_hash,c.payload,c.raw_size
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.contents c ON c.hash=r.content_hash
 WHERE r.id=$1 AND d.id=$2 AND encode(r.revision_hash,'hex')=$3 AND `+visibleRevision,r.RevisionID,r.DocumentID,r.Digest).Scan(&j.RevisionID,&j.DocumentID,&j.OriginID,&j.URL,&j.Title,&j.Snippet,&j.Headings,&j.ContentHash,&j.RevisionHash,&j.Frame,&j.RawSize)
 if errors.Is(e,sql.ErrNoRows){return Record{},ErrReconcileChanged};if e!=nil{return Record{},e};return record(j,p.Codec)
}
func(p ReconcilePostgres) Obsolete(ctx context.Context,r ReconcileCandidate)(bool,error){
 if p.DB==nil||r.Published{return false,errors.New("invalid obsolete check")}
 var ok bool
 e:=p.DB.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id
 WHERE r.id=$1 AND d.id=$2 AND encode(r.revision_hash,'hex')=$3 AND `+obsoleteRevision+`)`,r.RevisionID,r.DocumentID,r.Digest).Scan(&ok)
 return ok,e
}
