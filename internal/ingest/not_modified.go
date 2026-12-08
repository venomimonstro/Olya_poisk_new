package ingest

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "errors"
 "net/http"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/prediction"
)

// ConfirmNotModified never creates, unhides, publishes or replaces content.
// An exact strong response ETag must match the validator sent for this job.
// Only the same currently published latest revision can advance freshness.
func(s Store) ConfirmNotModified(ctx context.Context,j Job,requestTag string,h http.Header)error{
 origin,e:=validate(j);if e!=nil{return e}
 if s.DB==nil||!fetch.StrongETag(requestTag)||fetch.ResponseETag(h)!=requestTag{return ErrRejected}
 // Restrictive header changes are handled by the runner before this method.
 // As a defense in depth, any explicit X-Robots-Tag on a 304 requires full
 // policy processing instead of extending the cached validation here.
 if len(h.Values("X-Robots-Tag"))!=0{return ErrRejected}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 var actual string;var allowed bool;var version int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",j.OriginID).Scan(&actual,&allowed,&version)
 if e!=nil{return e};if actual!=origin||!allowed||version!=j.OriginPolicyVersion{return ErrRejected}
 var revision int64;var previous int
 e=tx.QueryRowContext(ctx,`SELECT etag_revision_id,refresh_interval_seconds FROM crawl.jobs
 WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6
 AND sitemap_depth=0 AND state='leased' AND robots_permitted AND page_permitted
 AND lease_until>clock_timestamp() AND etag_v1=$7 AND etag_revision_id IS NOT NULL
 AND etag_full_at>clock_timestamp()-interval '30 days' AND etag_full_at<=clock_timestamp()
 FOR UPDATE`,j.ID,j.OriginID,j.Generation,j.Token,j.URL,j.OriginPolicyVersion,requestTag).Scan(&revision,&previous)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 var document int64
 hash:=sha256.Sum256([]byte(j.URL))
 e=tx.QueryRowContext(ctx,`SELECT d.id FROM corpus.documents d JOIN corpus.revisions r ON r.document_id=d.id AND r.id=$3
 WHERE d.origin_id=$1 AND d.url=$2 AND d.url_hash=$5 AND d.allowed AND NOT d.crawl_hidden
 AND d.latest_revision_id=r.id AND d.published_revision_id=r.id
 AND r.policy_version=d.policy_version AND r.origin_policy_version=$4 FOR UPDATE OF d`,j.OriginID,j.URL,revision,version,hash[:]).Scan(&document)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 if _,e=tx.ExecContext(ctx,"UPDATE corpus.documents SET last_checked_at=clock_timestamp() WHERE id=$1",document);e!=nil{return e}
 interval:=crawlpolicy.NextSuccessfulRefresh(time.Duration(previous)*time.Second,true,true)
 if s.Prediction.Mode!=prediction.Off{
  var kind string;var policy int64
  if e=tx.QueryRowContext(ctx,"SELECT r.page_kind,r.policy_version FROM corpus.revisions r WHERE r.id=$1 AND r.document_id=$2",revision,document).Scan(&kind,&policy);e!=nil{return e}
  interval,e=s.predict(ctx,tx,j,interval,predictionObservation{origin:origin,kind:kind,prior:revision,revision:revision,policy:policy,conditional:true,header:h});if e!=nil{return e}
 }
 var id int64
 // Never extend etag_full_at on a 304. Force a new unconditional fetch no
 // later than its 30-day full-validation deadline, irrespective of interval.
 e=tx.QueryRowContext(ctx,`UPDATE crawl.jobs SET state='done',attempts=0,
 due_at=least(clock_timestamp()+($4::bigint*interval '1 second'),etag_full_at+interval '30 days'),
 refresh_interval_seconds=$4,lease_token=NULL,lease_until=NULL
 WHERE id=$1 AND generation=$2 AND lease_token=$3::uuid AND state='leased' AND lease_until>clock_timestamp() RETURNING id`,j.ID,j.Generation,j.Token,int64(interval/time.Second)).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 return tx.Commit()
}
