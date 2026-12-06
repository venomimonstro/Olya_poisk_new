package frontier

import (
 "context"
 "database/sql"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

// lockRobotsLease follows the origin -> job lock order of Reserve.
func(s Store) lockRobotsLease(ctx context.Context,tx *sql.Tx,l crawlrun.Lease)(bool,bool,error){
 origin,e:=originOf(l.URL)
 if e!=nil{return false,false,e}
 if _,e=validTarget(l,crawlrun.Robots,origin+"/robots.txt");e!=nil{return false,false,e}
 var actual string;var allowed bool;var version int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID).Scan(&actual,&allowed,&version)
 if e!=nil{return false,false,e}
 if actual!=origin||!allowed||version!=l.PolicyVersion{return false,false,ErrLease}
 var robots,page bool
 e=tx.QueryRowContext(ctx,`SELECT robots_permitted,page_permitted FROM crawl.jobs WHERE id=$1 AND origin_id=$2 AND generation=$3 AND policy_version=$4 AND lease_token=$5::uuid AND url=$6 AND sitemap_depth=$7 AND state='leased' AND lease_until>clock_timestamp()+interval '3 seconds' FOR UPDATE`,l.ID,l.OriginID,l.Generation,l.PolicyVersion,l.Token,l.URL,l.SitemapDepth).Scan(&robots,&page)
 if errors.Is(e,sql.ErrNoRows){return false,false,ErrLease}
 return robots,page,e
}

func(s Store) LoadRobots(ctx context.Context,l crawlrun.Lease)(fetch.Result,bool,error){
 var r fetch.Result
 if s.DB==nil{return r,false,errors.New("frontier unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return r,false,e};defer tx.Rollback()
 robots,page,e:=s.lockRobotsLease(ctx,tx,l);if e!=nil{return r,false,e};if robots||page{return r,false,ErrLease}
 e=tx.QueryRowContext(ctx,`SELECT status,body FROM crawl.robots_cache WHERE slot=$1%4096 AND origin_id=$1 AND policy_version=$2 AND expires_at>clock_timestamp()+interval '25 seconds'`,l.OriginID,l.PolicyVersion).Scan(&r.Status,&r.Body)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 origin,e:=originOf(l.URL);if e!=nil{return r,false,e};r.URL=origin+"/robots.txt"
 var id int64
 e=tx.QueryRowContext(ctx,`UPDATE crawl.jobs SET robots_permitted=true WHERE id=$1 AND lease_until>clock_timestamp()+interval '3 seconds' RETURNING id`,l.ID).Scan(&id)
 if e!=nil{return fetch.Result{},false,e}
 if e=tx.Commit();e!=nil{return fetch.Result{},false,e};return r,true,nil
}

func(s Store) SaveRobots(ctx context.Context,l crawlrun.Lease,r fetch.Result,ttl time.Duration)error{
 if s.DB==nil{return errors.New("frontier unavailable")}
 origin,e:=originOf(l.URL);if e!=nil{return e}
 if r.URL!=origin+"/robots.txt"||ttl<=0||ttl>15*time.Minute||len(r.Body)>16384||r.Status!=200&&r.Status!=404&&r.Status!=410||r.Status!=200&&len(r.Body)!=0||r.Status!=200&&ttl>5*time.Minute{return ErrLease}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 robots,page,e:=s.lockRobotsLease(ctx,tx,l);if e!=nil{return e};if !robots||page{return ErrLease}
 // Anchor expiry to lease start, not the end of fetch or a replay.
 _,e=tx.ExecContext(ctx,`INSERT INTO crawl.robots_cache(slot,origin_id,policy_version,status,body,expires_at)
 SELECT ($1%4096)::integer,$1,$2,$3,$4,j.lease_until-interval '30 seconds'+($5::bigint*interval '1 millisecond')
 FROM crawl.jobs j WHERE j.id=$6
 ON CONFLICT(slot) DO UPDATE SET origin_id=excluded.origin_id,policy_version=excluded.policy_version,status=excluded.status,body=excluded.body,expires_at=excluded.expires_at`,l.OriginID,l.PolicyVersion,r.Status,append([]byte{},r.Body...),ttl.Milliseconds(),l.ID)
 if e!=nil{return e};return tx.Commit()
}
