package frontier

import(
 "context"
 "database/sql"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
)

// ApplyRobotsDelay is authorized only after the logical robots prerequisite
// for this lease and before its page permit. Cached rules do not invent a
// new HTTP request; the persisted last permit is the pacing anchor.
func(s Store) ApplyRobotsDelay(ctx context.Context,l crawlrun.Lease,delay time.Duration)error{
 if s.DB==nil||delay<0||delay>crawlpolicy.MaxCrawlDelay||delay%time.Second!=0{return ErrLease}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 robots,page,e:=s.lockRobotsLease(ctx,tx,l);if e!=nil{return e};if !robots||page{return ErrLease}
 var id int64
 e=tx.QueryRowContext(ctx,`UPDATE crawl.origins SET robots_delay_seconds=$2,
 http_next_at=greatest(http_next_at,coalesce(last_permitted_at,'1970-01-01'::timestamptz)+greatest(1,$2::integer)*interval '1 second'),
 next_allowed_at=greatest(next_allowed_at,coalesce(last_permitted_at,'1970-01-01'::timestamptz)+greatest(1,$2::integer)*interval '1 second')
 WHERE id=$1 AND EXISTS(SELECT 1 FROM crawl.jobs WHERE id=$3 AND lease_until>clock_timestamp()+interval '3 seconds') RETURNING id`,l.OriginID,int(delay/time.Second),l.ID).Scan(&id)
 if e!=nil{return e};return tx.Commit()
}
