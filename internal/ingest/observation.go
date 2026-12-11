package ingest

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

// HideSQL is intentionally separate from administrative RevokeSQL.
// It removes the visible pointer and fences previously produced revisions.
const HideSQL = `
WITH changed AS (
 UPDATE corpus.documents SET crawl_hidden=true,published_revision_id=NULL,
 policy_version=policy_version+1,last_checked_at=clock_timestamp()
 WHERE id=$1 AND NOT crawl_hidden RETURNING id
), tick AS (
 UPDATE corpus.publication_clock SET version=version+1
 WHERE singleton AND EXISTS(SELECT 1 FROM changed) RETURNING version
)
INSERT INTO corpus.publication_events(version,document_id,revision_id)
SELECT tick.version,changed.id,NULL FROM changed CROSS JOIN tick
RETURNING version
`

// CompleteObservation is trusted data-plane only. The caller must independently
// establish the outcome, not accept arbitrary worker-supplied revocations.
// No HTTP or parser work is performed within the transaction.
func(s Store) CompleteObservation(ctx context.Context,j Job,kind string)error{
 if kind=="quality_rejected"{return ErrRejected}
 return s.completeObservation(ctx,j,kind,document.QualityOK)
}
// Only the trusted extracted-content path may supply a quality reason.
func(s Store) CompleteQuality(ctx context.Context,j Job,reason document.QualityReason)error{
 if !reason.Rejected(){return ErrRejected}
 if e:=s.completeObservation(ctx,j,"quality_rejected",reason);e!=nil{return e}
 // The page is already hidden. Site quarantine uses a separate bounded
 // transaction so it never inverts the admission/registration lock order.
 switch reason{
 case document.QualityAdultMedia,document.QualityRestrictedOffer,document.QualityUnsafeCommercial,document.QualityDoorwaySpam,document.QualityParked:
  var blocked bool
  if e:=s.DB.QueryRowContext(ctx,"SELECT crawl.quarantine_quality_origin($1,$2)",j.OriginID,j.OriginPolicyVersion).Scan(&blocked);e!=nil{return e}
 }
 return nil
}
func(s Store) completeObservation(ctx context.Context,j Job,kind string,reason document.QualityReason)error{
 origin,e:=validate(j);if e!=nil{return e}
 if s.DB==nil{return errors.New("ingestion unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 var actual string;var allowed bool;var version int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",j.OriginID).Scan(&actual,&allowed,&version)
 if e!=nil{return e};if actual!=origin||!allowed||version!=j.OriginPolicyVersion{return ErrRejected}
 var attempts int;var robots,page bool
 e=tx.QueryRowContext(ctx,`SELECT attempts,robots_permitted,page_permitted FROM crawl.jobs WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6 AND sitemap_depth=0 AND state='leased' AND lease_until>clock_timestamp() FOR UPDATE`,j.ID,j.OriginID,j.Generation,j.Token,j.URL,j.OriginPolicyVersion).Scan(&attempts,&robots,&page)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 plan,e:=crawlpolicy.PlanObservation(kind,attempts);if e!=nil{return e}
 if plan.Hide{
  if !robots||kind!="denied"&&!page||kind=="denied"&&page{return ErrRejected}
  hash:=sha256.Sum256([]byte(j.URL));var id int64;var actualURL string;var hidden bool
  e=tx.QueryRowContext(ctx,"SELECT id,url,crawl_hidden FROM corpus.documents WHERE origin_id=$1 AND url_hash=$2 FOR UPDATE",j.OriginID,hash[:]).Scan(&id,&actualURL,&hidden)
  if e==nil{
   if actualURL!=j.URL{return ErrRejected}
   if !hidden{var event int64;if e=tx.QueryRowContext(ctx,HideSQL,id).Scan(&event);e!=nil{return e}}else{
    if _,e=tx.ExecContext(ctx,"UPDATE corpus.documents SET last_checked_at=clock_timestamp() WHERE id=$1",id);e!=nil{return e}
   }
  }else if !errors.Is(e,sql.ErrNoRows){return e}
 }
 state:="done";nextAttempts:=0
 if plan.Retry{
  nextAttempts=attempts
  if kind=="budget_deferred"||kind=="pacing_deferred"{state="queued";nextAttempts=attempts-1}else if attempts>=5{state="failed"}else{state="queued"}
 }
 var id int64
 e=tx.QueryRowContext(ctx,`UPDATE crawl.jobs SET state=$4,attempts=$5,due_at=clock_timestamp()+($6::bigint*interval '1 second'),lease_token=NULL,lease_until=NULL,etag_v1='',etag_revision_id=NULL,etag_full_at=NULL,quality_reason=CASE WHEN $7::text<>'' THEN $7::text ELSE quality_reason END,quality_rejected_at=CASE WHEN $7::text<>'' THEN clock_timestamp() ELSE quality_rejected_at END WHERE id=$1 AND generation=$2 AND lease_token=$3::uuid AND state='leased' AND lease_until>clock_timestamp() RETURNING id`,j.ID,j.Generation,j.Token,state,nextAttempts,int64(plan.Delay/time.Second),string(reason)).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 return tx.Commit()
}
