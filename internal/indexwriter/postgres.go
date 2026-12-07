package indexwriter

import(
 "context"
 "database/sql"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
)

type Postgres struct{DB *sql.DB}

func(p Postgres) Claim(ctx context.Context,token string)(*Job,error){
 if p.DB==nil{return nil,errors.New("missing index database")}
 var j Job;j.Token=token
 e:=p.DB.QueryRowContext(ctx,`
 WITH candidate AS (
  SELECT revision_id FROM corpus.index_outbox
  WHERE attempts<10 AND due_at<=clock_timestamp()
  AND (lease_until IS NULL OR lease_until<=clock_timestamp())
  ORDER BY due_at,revision_id LIMIT 1 FOR UPDATE SKIP LOCKED
 ), leased AS (
  UPDATE corpus.index_outbox q SET lease_token=$1::uuid,
  lease_until=clock_timestamp()+interval '30 seconds',attempts=attempts+1
  FROM candidate c WHERE q.revision_id=c.revision_id RETURNING q.revision_id,q.attempts
 )
 SELECT r.id,d.id,o.id,d.url,r.title,r.snippet,r.headings,r.content_hash,r.revision_hash,c.payload,c.raw_size,l.attempts,
 coalesce(d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND d.latest_revision_id=r.id AND d.policy_version=r.policy_version AND o.policy_version=r.origin_policy_version,false)
 FROM leased l JOIN corpus.revisions r ON r.id=l.revision_id
 JOIN corpus.documents d ON d.id=r.document_id JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.contents c ON c.hash=r.content_hash
 `,token).Scan(&j.RevisionID,&j.DocumentID,&j.OriginID,&j.URL,&j.Title,&j.Snippet,&j.Headings,&j.ContentHash,&j.RevisionHash,&j.Frame,&j.RawSize,&j.Attempts,&j.Eligible)
 if errors.Is(e,sql.ErrNoRows){return nil,nil};if e!=nil{return nil,e};return &j,nil
}
func(p Postgres) Finish(ctx context.Context,j Job,written bool)error{
 tx,e:=p.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 var originID,originPolicy,docID,docPolicy int64;var originAllowed,docAllowed,hidden bool
 var latest,published sql.NullInt64
 if e=tx.QueryRowContext(ctx,publication.LockOriginSQL,j.OriginID).Scan(&originID,&originAllowed,&originPolicy);e!=nil{return e}
 if e=tx.QueryRowContext(ctx,publication.LockDocumentSQL,j.DocumentID,j.OriginID).Scan(&docID,&docAllowed,&docPolicy,&latest,&published);e!=nil{return e}
 if e=tx.QueryRowContext(ctx,"SELECT crawl_hidden FROM corpus.documents WHERE id=$1",j.DocumentID).Scan(&hidden);e!=nil{return e}
 var revID int64
 e=tx.QueryRowContext(ctx,"SELECT revision_id FROM corpus.index_outbox WHERE revision_id=$1 AND lease_token=$2::uuid AND lease_until>clock_timestamp() FOR UPDATE",j.RevisionID,j.Token).Scan(&revID)
 if errors.Is(e,sql.ErrNoRows){return ErrLeaseLost};if e!=nil{return e}
 var rp,op int64
 if e=tx.QueryRowContext(ctx,"SELECT policy_version,origin_policy_version FROM corpus.revisions WHERE id=$1 AND document_id=$2",j.RevisionID,j.DocumentID).Scan(&rp,&op);e!=nil{return e}
 eligible:=originAllowed&&docAllowed&&!hidden&&latest.Valid&&latest.Int64==j.RevisionID&&rp==docPolicy&&op==originPolicy
 if eligible{
  if !written{return errors.New("eligible revision has not been verified")}
  if _,e=tx.ExecContext(ctx,"UPDATE corpus.revisions SET indexed_at=clock_timestamp() WHERE id=$1",j.RevisionID);e!=nil{return e}
  if !published.Valid||published.Int64!=j.RevisionID{
   var version int64
   if e=tx.QueryRowContext(ctx,publication.PublishSQL,j.DocumentID,j.RevisionID).Scan(&version);e!=nil{return e}
  }
 }
 // Superseded jobs may be retired without touching their immutable index
 // rows. Physical deletion must be handled by separate reconciliation.
 res,e:=tx.ExecContext(ctx,"DELETE FROM corpus.index_outbox WHERE revision_id=$1 AND lease_token=$2::uuid AND lease_until>clock_timestamp()",j.RevisionID,j.Token)
 if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil{return e};if n!=1{return ErrLeaseLost}
 return tx.Commit()
}
func(p Postgres) Retry(ctx context.Context,j Job)error{
 delay:=time.Minute
 for i:=1;i<j.Attempts&&delay<time.Hour;i++{delay*=2}
 if delay>time.Hour{delay=time.Hour}
 res,e:=p.DB.ExecContext(ctx,`UPDATE corpus.index_outbox SET lease_token=NULL,lease_until=NULL,due_at=clock_timestamp()+($3::bigint*interval '1 second') WHERE revision_id=$1 AND lease_token=$2::uuid AND lease_until>clock_timestamp()`,j.RevisionID,j.Token,int64(delay/time.Second))
 if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil{return e};if n!=1{return ErrLeaseLost};return nil
}
