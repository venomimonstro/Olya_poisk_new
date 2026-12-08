package frontier

import (
 "context"
 "database/sql"
 "errors"
)

// RequeueDue promotes one due completed or paused job per transaction.
// The capacity lock is shared with new admissions, so refresh cannot exceed
// the pending caps. Origin locks are taken before job locks. Paused jobs
// retain their attempt count. Exhausted transient failures become eligible
// only after an additional seven-day cooldown; policy checks still apply.
func(s Store) RequeueDue(ctx context.Context)(bool,error){
 if s.DB==nil{return false,errors.New("frontier unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return false,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return false,e}
 var singleton bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&singleton);e!=nil{return false,e}
 var global,perOrigin int
 if e=tx.QueryRowContext(ctx,"SELECT max_pending,max_per_origin FROM crawl.capacity WHERE singleton").Scan(&global,&perOrigin);e!=nil{return false,e}
 var pending int
 if e=tx.QueryRowContext(ctx,"SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')").Scan(&pending);e!=nil{return false,e}
 if pending>=global{return false,nil}
 var origin int64
 e=tx.QueryRowContext(ctx,`
 SELECT o.id FROM crawl.origins o
 WHERE o.allowed AND o.index_approved AND o.next_allowed_at<=clock_timestamp() AND EXISTS (
  SELECT 1 FROM crawl.jobs j LEFT JOIN corpus.documents d
   ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash
  WHERE j.origin_id=o.id AND ((j.state='done' OR (j.state='paused' AND j.attempts<5)) AND j.due_at<=clock_timestamp() OR (j.state='failed' AND j.attempts=5 AND j.due_at<=clock_timestamp()-interval '7 days'))
  AND (d.id IS NULL OR (d.allowed AND d.url=j.url))
 )
 AND (SELECT count(*) FROM crawl.jobs a WHERE a.origin_id=o.id AND a.state IN ('queued','leased'))<$1
 ORDER BY o.next_allowed_at,o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED
 `,perOrigin).Scan(&origin)
 if errors.Is(e,sql.ErrNoRows){return false,nil};if e!=nil{return false,e}
 var id int64
 e=tx.QueryRowContext(ctx,`
 WITH ready AS (
  SELECT j.id FROM crawl.jobs j LEFT JOIN corpus.documents d
   ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash
  WHERE j.origin_id=$1 AND ((j.state='done' OR (j.state='paused' AND j.attempts<5)) AND j.due_at<=clock_timestamp() OR (j.state='failed' AND j.attempts=5 AND j.due_at<=clock_timestamp()-interval '7 days'))
  AND (d.id IS NULL OR (d.allowed AND d.url=j.url))
  ORDER BY CASE WHEN j.state='failed' THEN 1 ELSE 0 END,j.due_at,j.priority DESC,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
 )
 UPDATE crawl.jobs j SET state='queued',attempts=CASE WHEN j.state='paused' THEN j.attempts ELSE 0 END,robots_permitted=false,page_permitted=false
 FROM ready r WHERE j.id=r.id RETURNING j.id
 `,origin).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return false,nil};if e!=nil{return false,e}
 if e=tx.Commit();e!=nil{return false,e};return true,nil
}
