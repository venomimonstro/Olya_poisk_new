package frontier

import (
 "context"
 "database/sql"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
)

// DeferOrigin extends (never shortens) the host's scheduling delay after a
// permitted HTTP observation. It does not change publication or release a
// lease. Origin -> job lock ordering matches Reserve and ingestion.
func(s Store) DeferOrigin(ctx context.Context,l crawlrun.Lease,p crawlrun.Purpose,delay time.Duration)error{
 if s.DB==nil||delay<time.Minute||delay>crawlpolicy.MaxOriginBackoff{return ErrLease}
 origin,e:=originOf(l.URL);if e!=nil{return e}
 target:=l.URL;if p==crawlrun.Robots{target=origin+"/robots.txt"}
 if _,e=validTarget(l,p,target);e!=nil{return e}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return e}
 var actual string;var allowed bool;var version int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID).Scan(&actual,&allowed,&version)
 if e!=nil{return e};if actual!=origin||!allowed||version!=l.PolicyVersion{return ErrLease}
 var id int64
 e=tx.QueryRowContext(ctx,`SELECT id FROM crawl.jobs
 WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6
 AND sitemap_depth=$7 AND state='leased' AND lease_until>clock_timestamp()
 AND robots_permitted AND (($8::text='robots' AND NOT page_permitted) OR ($8::text='page' AND page_permitted))
 FOR UPDATE`,l.ID,l.OriginID,l.Generation,l.Token,l.URL,l.PolicyVersion,l.SitemapDepth,string(p)).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return ErrLease};if e!=nil{return e}
 // Round an HTTP-date difference up, never shortening the requested pause.
 e=tx.QueryRowContext(ctx,`UPDATE crawl.origins SET next_allowed_at=greatest(next_allowed_at,clock_timestamp()+($2::bigint*interval '1 second'))
 WHERE id=$1 AND EXISTS(SELECT 1 FROM crawl.jobs WHERE id=$3 AND lease_until>clock_timestamp())
 RETURNING id`,l.OriginID,int64((delay+time.Second-1)/time.Second),id).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return ErrLease};if e!=nil{return e}
 return tx.Commit()
}
