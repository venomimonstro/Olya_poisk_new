package frontier

import (
 "context"
 "database/sql"
 "errors"
)

// PauseBlocked removes up to 100 queued jobs of one blocked origin or
// manually denied document from pending capacity. Never cancel live leases.
// Only decreases pending count, so no admission capacity lock is required.
// Origin -> job locks serialize with claim, ingest and policy changes.
func(s Store) PauseBlocked(ctx context.Context)(int64,error){
 if s.DB==nil{return 0,errors.New("frontier unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return 0,e}
 var origin int64;var allowed bool
 e=tx.QueryRowContext(ctx,`SELECT o.id,o.allowed AND o.index_approved FROM crawl.origins o
 WHERE EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=o.id AND j.state='queued'
 AND (NOT o.allowed OR NOT o.index_approved OR EXISTS(SELECT 1 FROM corpus.documents d
 WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url))))
 ORDER BY o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED`).Scan(&origin,&allowed)
 if errors.Is(e,sql.ErrNoRows){return 0,nil};if e!=nil{return 0,e}
 // Re-evaluate document permission in a new READ COMMITTED statement.
 // Concurrent reapproval can only cause a temporary pause, never a fetch.
 res,e:=tx.ExecContext(ctx,`WITH blocked AS (
 SELECT j.id FROM crawl.jobs j WHERE j.origin_id=$1 AND j.state='queued'
 AND (NOT $2::boolean OR EXISTS(SELECT 1 FROM corpus.documents d
 WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url)))
 ORDER BY j.id LIMIT 100 FOR UPDATE OF j SKIP LOCKED
 ) UPDATE crawl.jobs j SET state='paused',robots_permitted=false,page_permitted=false,
 etag_v1='',etag_revision_id=NULL,etag_full_at=NULL FROM blocked b WHERE j.id=b.id`,origin,allowed)
 if e!=nil{return 0,e};n,e:=res.RowsAffected();if e!=nil{return 0,e}
 if e=tx.Commit();e!=nil{return 0,e};return n,nil
}
