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
 // Keep the same bounded root headroom as automatic inner discovery.
 global-=rootHeadroom(global)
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
  ORDER BY CASE WHEN j.state='paused' AND j.attempts=0 AND d.id IS NULL THEN 0 WHEN j.state='failed' THEN 2 ELSE 1 END,j.due_at,j.priority DESC,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
 )
 UPDATE crawl.jobs j SET state='queued',attempts=CASE WHEN j.state='paused' THEN j.attempts ELSE 0 END,robots_permitted=false,page_permitted=false
 FROM ready r WHERE j.id=r.id RETURNING j.id
 `,origin).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return false,nil};if e!=nil{return false,e}
 if e=tx.Commit();e!=nil{return false,e};return true,nil
}

// RequeueBatch uses the same capacity and origin locks as RequeueDue.
// The batch never reserves network permits or leases. One origin per tx,
// at most 16 rows, with overdue aging ahead of recently due jobs.
func(s Store) RequeueBatch(ctx context.Context,limit int)(int64,error){
 if limit<1||limit>16{return 0,errors.New("invalid refresh batch")}
 if s.DB==nil{return 0,errors.New("frontier unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return 0,e}
 var singleton bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&singleton);e!=nil{return 0,e}
 var global,perOrigin int
 if e=tx.QueryRowContext(ctx,"SELECT max_pending,max_per_origin FROM crawl.capacity WHERE singleton").Scan(&global,&perOrigin);e!=nil{return 0,e}
 var pending int
 if e=tx.QueryRowContext(ctx,"SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')").Scan(&pending);e!=nil{return 0,e}
 global-=rootHeadroom(global)
 if pending>=global{return 0,nil}
 if global-pending<limit{limit=global-pending}
 var origin int64
 e=tx.QueryRowContext(ctx,`
 SELECT o.id FROM crawl.origins o
 WHERE o.allowed AND o.index_approved AND o.next_allowed_at<=statement_timestamp() AND EXISTS (
  SELECT 1 FROM crawl.jobs j LEFT JOIN corpus.documents d
   ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash
  WHERE j.origin_id=o.id AND ((j.state='done' OR (j.state='paused' AND j.attempts<5)) AND j.due_at<=statement_timestamp() OR (j.state='failed' AND j.attempts=5 AND j.due_at<=statement_timestamp()-interval '7 days'))
  AND (d.id IS NULL OR (d.allowed AND d.url=j.url))
 )
 AND (SELECT count(*) FROM crawl.jobs a WHERE a.origin_id=o.id AND a.state IN ('queued','leased'))<$1
 ORDER BY o.next_allowed_at,o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED
 `,perOrigin).Scan(&origin)
 if errors.Is(e,sql.ErrNoRows){return 0,nil};if e!=nil{return 0,e}
 var originPending int
 if e=tx.QueryRowContext(ctx,"SELECT count(*) FROM crawl.jobs WHERE origin_id=$1 AND state IN ('queued','leased')",origin).Scan(&originPending);e!=nil{return 0,e}
 if perOrigin-originPending<limit{limit=perOrigin-originPending};if limit<1{return 0,nil}
 result,e:=tx.ExecContext(ctx,`
 WITH ready AS (
  SELECT j.id FROM crawl.jobs j LEFT JOIN corpus.documents d
   ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash
  WHERE j.origin_id=$1 AND ((j.state='done' OR (j.state='paused' AND j.attempts<5)) AND j.due_at<=statement_timestamp() OR (j.state='failed' AND j.attempts=5 AND j.due_at<=statement_timestamp()-interval '7 days'))
  AND (d.id IS NULL OR (d.allowed AND d.url=j.url))
  ORDER BY CASE WHEN j.due_at<=statement_timestamp()-interval '24 hours' THEN 0 ELSE 1 END,
   CASE WHEN j.due_at<=statement_timestamp()-interval '24 hours' THEN j.due_at END,
   CASE WHEN j.state='paused' AND j.attempts=0 AND d.id IS NULL THEN 0 WHEN j.state='failed' THEN 2 ELSE 1 END,j.due_at,j.priority DESC,j.id LIMIT $2 FOR UPDATE OF j SKIP LOCKED
 )
 UPDATE crawl.jobs j SET state='queued',attempts=CASE WHEN j.state='paused' THEN j.attempts ELSE 0 END,robots_permitted=false,page_permitted=false
 FROM ready r WHERE j.id=r.id
 `,origin,limit)
 if e!=nil{return 0,e};n,e:=result.RowsAffected();if e!=nil||n<0||n>int64(limit){return 0,errors.New("invalid refresh batch acknowledgment")}
 if e=tx.Commit();e!=nil{return 0,e};return n,nil
}

// Preserve capacity for newly approved domains. Never reserve more than 5%.
func rootHeadroom(max int)int{if max<=0{return 0};n:=max/20;if n>1000{return 1000};return n}
