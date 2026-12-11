package frontier

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "errors"
 "fmt"
 "net/url"
 "regexp"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

var ErrLease=errors.New("crawl lease invalid")
var ErrBudget=crawlrun.ErrBudget
// Global spacing comes from the operator-controlled shared budget row.
var leaseToken=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Store belongs exclusively to the trusted scheduler/data process.
// Do not give the crawler a database pool.
type Store struct{DB *sql.DB; BatchDiscovery bool}

func newToken()(string,error){
 var b [16]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",e}
 b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128
 return fmt.Sprintf("%x-%x-%x-%x-%x",b[:4],b[4:6],b[6:8],b[8:10],b[10:]),nil
}
func originOf(raw string)(string,error){
 n,e:=registry.Normalize(raw);if e!=nil||n!=raw{return "",ErrLease}
 u,e:=url.Parse(n);if e!=nil{return "",e}
 return u.Scheme+"://"+u.Host,nil
}
func(s Store) Admit(ctx context.Context,originID int64,raw string,priority int,due time.Time)(int64,bool,error){
 origin,e:=originOf(raw)
 if e!=nil||originID<=0||priority<0||priority>1000||due.IsZero()||raw==origin+"/robots.txt"{return 0,false,ErrLease}
 if s.DB==nil{return 0,false,errors.New("frontier unavailable")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,false,e};defer tx.Rollback()
 var locked bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&locked);e!=nil{return 0,false,e}
 var actual string;var allowed bool
 if e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved FROM crawl.origins WHERE id=$1 FOR SHARE",originID).Scan(&actual,&allowed);e!=nil{return 0,false,e}
 if actual!=origin||!allowed{return 0,false,ErrLease}
 hash:=sha256.Sum256([]byte(raw));var id int64
 e=tx.QueryRowContext(ctx,AdmitSQL,originID,raw,hash[:],priority,due).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return 0,false,nil};if e!=nil{return 0,false,e}
 if e=tx.Commit();e!=nil{return 0,false,e};return id,true,nil
}
func(s Store) Claim(ctx context.Context)(*crawlrun.Lease,error){
 if s.DB==nil{return nil,errors.New("frontier unavailable")}
 token,e:=newToken();if e!=nil{return nil,e}
 l:=crawlrun.Lease{Token:token}
 e=s.DB.QueryRowContext(ctx,LeaseSQL,token).Scan(&l.ID,&l.OriginID,&l.URL,&l.Generation,&l.Until,&l.PolicyVersion,&l.SitemapDepth)
 if errors.Is(e,sql.ErrNoRows){return nil,nil};if e!=nil{return nil,e};return &l,nil
}
func(s Store) Recover(ctx context.Context)(int64,error){
 if s.DB==nil{return 0,errors.New("frontier unavailable")}
 r,e:=s.DB.ExecContext(ctx,RecoverSQL);if e!=nil{return 0,e}
 n,e:=r.RowsAffected();if e!=nil{return 0,e}
 paused,e:=s.PauseBlocked(ctx);return n+paused,e
}
func validTarget(l crawlrun.Lease,p crawlrun.Purpose,target string)(string,error){
 if l.ID<=0||l.OriginID<=0||l.Generation<=0||l.PolicyVersion<=0||l.SitemapDepth<0||l.SitemapDepth>3||!leaseToken.MatchString(l.Token){return "",ErrLease}
 origin,e:=originOf(l.URL);if e!=nil{return "",e}
 if (p==crawlrun.Robots&&target==origin+"/robots.txt")||(p==crawlrun.Page&&target==l.URL&&target!=origin+"/robots.txt"){return origin,nil}
 return "",ErrLease
}
// Reserve persists a shared permit before an HTTP request starts. No permits
// are refunded on transport failure. Waiting never holds a DB transaction.
// The caller must not initiate network I/O until this method succeeds.
func(s Store) Reserve(ctx context.Context,l crawlrun.Lease,p crawlrun.Purpose,target string)error{
 origin,e:=validTarget(l,p,target);if e!=nil{return e}
 if s.DB==nil{return errors.New("frontier unavailable")}
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 for {
  wait,e:=s.reserveOnce(ctx,l,origin,p);if e!=nil{return e};if wait<=0{return nil}
  t:=time.NewTimer(wait)
  select{case <-ctx.Done():t.Stop();if errors.Is(ctx.Err(),context.DeadlineExceeded){return crawlrun.ErrPacing};return ctx.Err();case <-t.C:}
 }
}
func(s Store) reserveOnce(ctx context.Context,l crawlrun.Lease,origin string,p crawlrun.Purpose)(time.Duration,error){
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return 0,e}
 var actual string;var allowed bool;var policy int64;var hostNext time.Time
 // coalesce -infinity to a finite value so standard SQL drivers can decode it.
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version,greatest(http_next_at,'1970-01-01'::timestamptz) FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID).Scan(&actual,&allowed,&policy,&hostNext)
 if e!=nil{return 0,e};if actual!=origin||!allowed||policy!=l.PolicyVersion{return 0,ErrLease}
 var until time.Time;var robotsIssued,pageIssued bool
 e=tx.QueryRowContext(ctx,`SELECT lease_until,robots_permitted,page_permitted FROM crawl.jobs WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6 AND sitemap_depth=$7 AND state='leased' FOR UPDATE`,l.ID,l.OriginID,l.Generation,l.Token,l.URL,l.PolicyVersion,l.SitemapDepth).Scan(&until,&robotsIssued,&pageIssued)
 if errors.Is(e,sql.ErrNoRows){return 0,ErrLease};if e!=nil{return 0,e}
 if !permitAvailable(p,robotsIssued,pageIssued){return 0,ErrLease}
 // A manual denial must not consume HTTP budget. Check the exact document
 // under a shared lock; crawl_hidden is intentionally not considered.
 hash:=sha256.Sum256([]byte(l.URL));var actualURL string;var docAllowed bool
 e=tx.QueryRowContext(ctx,"SELECT url,allowed FROM corpus.documents WHERE origin_id=$1 AND url_hash=$2 FOR SHARE",l.OriginID,hash[:]).Scan(&actualURL,&docAllowed)
 if e==nil{if !docAllowed||actualURL!=l.URL{return 0,ErrLease}}else if !errors.Is(e,sql.ErrNoRows){return 0,e}
 var day,probeDay string;var count,limit,reserve,spacing,probeUsed int;var globalNext time.Time
 e=tx.QueryRowContext(ctx,`SELECT to_char(b.budget_day,'YYYY-MM-DD'),b.reserved_count,b.daily_limit,greatest(b.next_at,'1970-01-01'::timestamptz),b.discovery_reserve,b.request_interval_ms FROM crawl.http_budget b WHERE b.singleton FOR UPDATE OF b`).Scan(&day,&count,&limit,&globalNext,&reserve,&spacing)
 if e!=nil{return 0,e}
 e=tx.QueryRowContext(ctx,`SELECT to_char(budget_day,'YYYY-MM-DD'),reserved FROM crawl.discovery_budget WHERE singleton`).Scan(&probeDay,&probeUsed)
 if e!=nil{return 0,e}
 var now time.Time;var today string
 e=tx.QueryRowContext(ctx,"SELECT n,to_char(n AT TIME ZONE 'UTC','YYYY-MM-DD') FROM (SELECT clock_timestamp() AS n) t").Scan(&now,&today);if e!=nil{return 0,e}
 if until.Sub(now)<=3*time.Second{return 0,ErrLease}
 // Refuse to reset the counter if the database clock moved backwards a day.
 if today<day||today<probeDay{return 0,errors.New("crawl clock rollback")}
 if today>day{count=0}
 if probeDay!=today{probeUsed=0}
 if count>=ordinaryBudgetLimit(limit,reserve,probeUsed){return 0,ErrBudget}
 if spacing<100||spacing>1000{return 0,ErrBudget}
 next:=hostNext;if globalNext.After(next){next=globalNext}
 if next.After(now){
  wait:=next.Sub(now)
  if wait>5*time.Second||until.Sub(next)<=3*time.Second{return 0,crawlrun.ErrPacing}
  return wait,nil
 }
 if _,e=tx.ExecContext(ctx,`UPDATE crawl.http_budget SET budget_day=$1::date,reserved_count=$2,next_at=$3 WHERE singleton`,today,count+1,now.Add(time.Duration(spacing)*time.Millisecond));e!=nil{return 0,e}
 if _,e=tx.ExecContext(ctx,`UPDATE crawl.origins SET last_permitted_at=$1,
 http_next_at=greatest(http_next_at,$1::timestamptz+greatest(1,robots_delay_seconds)*interval '1 second'),
 next_allowed_at=greatest(next_allowed_at,$1::timestamptz+greatest(1,robots_delay_seconds)*interval '1 second')
 WHERE id=$2`,now,l.OriginID);e!=nil{return 0,e}
 // The locked job permits exactly one robots operation followed by at most
 // one page operation in this lease. A new lease resets both flags.
 if p==crawlrun.Robots{
  _,e=tx.ExecContext(ctx,"UPDATE crawl.jobs SET robots_permitted=true WHERE id=$1",l.ID)
 }else{
  _,e=tx.ExecContext(ctx,"UPDATE crawl.jobs SET page_permitted=true WHERE id=$1",l.ID)
 }
 if e!=nil{return 0,e}
 return 0,tx.Commit()
}
func permitAvailable(p crawlrun.Purpose,robotsIssued,pageIssued bool)bool{
 switch p{
 case crawlrun.Robots:return !robotsIssued&&!pageIssued
 case crawlrun.Page:return robotsIssued&&!pageIssued
 default:return false
 }
}

// A reserved probe request is already part of the global count. Release
// only its consumed share of the ring-fenced allocation to ordinary work.
func ordinaryBudgetLimit(total,reserve,used int)int{
 remaining:=reserve-used;if remaining<0{remaining=0}
 if remaining>total{return 0};return total-remaining
}
