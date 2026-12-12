package frontier

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/sitemap"
)

// All map admissions hold the same capacity lock as ordinary admissions.
const admitMapsBatchSQL=`
WITH candidates AS (
 SELECT value AS url,sha256(convert_to(value,'UTF8')) AS hash,ordinality AS pos
 FROM jsonb_array_elements_text($2::jsonb) WITH ORDINALITY
), unique_urls AS (
 SELECT DISTINCT ON (hash) url,hash,pos FROM candidates ORDER BY hash,pos
), room AS (
 SELECT greatest(0,least(c.max_retained-(SELECT count(*) FROM crawl.jobs),
 o.discovery_limit-(SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id),
 $4::integer-(SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id AND sitemap_depth>0),
 c.max_pending-least(1000,c.max_pending/20)-(SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')),
 c.max_per_origin-(SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id AND state IN ('queued','leased')))) AS n
 FROM crawl.origins o CROSS JOIN crawl.capacity c
 WHERE o.id=$1 AND o.allowed AND o.index_approved AND c.singleton
)
INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth)
SELECT $1,u.url,u.hash,260,clock_timestamp(),$3 FROM unique_urls u
WHERE NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=$1 AND j.url_hash=u.hash)
ORDER BY u.pos LIMIT coalesce((SELECT n FROM room),0)
ON CONFLICT(origin_id,url_hash) DO NOTHING
`
func admitMaps(ctx context.Context,tx *sql.Tx,originID int64,depth int,maps []string)(int,error){
 if tx==nil||originID<1||depth<1||depth>sitemap.MaxDepth||len(maps)>sitemap.MaxChildren{return 0,ErrLease}
 if len(maps)==0{return 0,nil}
 raw,e:=json.Marshal(maps);if e!=nil||len(raw)>64<<10{return 0,ErrLease}
 result,e:=tx.ExecContext(ctx,admitMapsBatchSQL,originID,string(raw),depth,sitemap.MaxMapsPerOrigin);if e!=nil{return 0,e}
 n,e:=result.RowsAffected();if e!=nil||n<0||n>int64(len(maps)){return 0,errors.New("invalid sitemap admission acknowledgment")}
 return int(n),nil
}

// CompleteSitemap never touches corpus tables. Parse outside the transaction;
// commit the typed job completion and bounded admissions together.
func(s Store) CompleteSitemap(ctx context.Context,l crawlrun.Lease,o crawlrun.Observation)error{
 if s.DB==nil||l.SitemapDepth<1||l.SitemapDepth>sitemap.MaxDepth||o.URL!=l.URL{return ErrLease}
 origin,e:=validTarget(l,crawlrun.Page,l.URL);if e!=nil{return e}
 var plan sitemap.Traversal;var parseErr error
 if o.Outcome==crawlrun.Candidate{
  if o.Status!=200{return ErrLease}
  known,err:=s.sitemapKnown(ctx,l.OriginID)
  if err!=nil{return err}
  plan,parseErr=sitemap.PlanProgressive(ctx,l.URL,l.SitemapDepth,o.Body,time.Now(),func(u string)bool{return known[sha256.Sum256([]byte(u))]})
  if parseErr!=nil{o.Outcome=crawlrun.Retry;o.Body=nil}
 }else if len(o.Body)!=0{return ErrLease}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return e}
 var locked bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&locked);e!=nil{return e}
 var actual string;var allowed bool;var version int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID).Scan(&actual,&allowed,&version)
 if e!=nil{return e};if !allowed||actual!=origin||version!=l.PolicyVersion{return ErrLease}
 var attempts int;var robots,page,ownerSubmitted bool
 e=tx.QueryRowContext(ctx,`SELECT attempts,robots_permitted,page_permitted,webmaster_submitted_at IS NOT NULL FROM crawl.jobs
 WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6 AND sitemap_depth=$7
 AND state='leased' AND lease_until>clock_timestamp() FOR UPDATE`,l.ID,l.OriginID,l.Generation,l.Token,l.URL,l.PolicyVersion,l.SitemapDepth).Scan(&attempts,&robots,&page,&ownerSubmitted)
 if errors.Is(e,sql.ErrNoRows){return ErrLease};if e!=nil{return e}
 state:="done";nextAttempts:=0;delay:=7*24*time.Hour
 if o.Outcome==crawlrun.Candidate{
  if !robots||!page{return ErrLease}
  inserted:=0
  if len(plan.Maps)>0{
   seen,err:=knownLinks(ctx,tx,l.OriginID,plan.Maps);if err!=nil{return err}
   var freshMaps []string;for _,u:=range plan.Maps{if !seen[u]{freshMaps=append(freshMaps,u)}}
   inserted,e=admitMaps(ctx,tx,l.OriginID,l.SitemapDepth+1,freshMaps);if e!=nil{return e}
  }
  if plan.ProductFeed{
   delay=24*time.Hour
   if ownerSubmitted{if e=replaceProductOffers(ctx,tx,l,plan.Offers);e!=nil{return e}}
   n,err:=admitFeedPages(ctx,tx,l,origin,plan.Offers);if err!=nil{return err};inserted+=n
  }else{
  known,err:=knownLinks(ctx,tx,l.OriginID,plan.Pages);if err!=nil{return err}
  fresh:=make([]string,0,len(plan.Pages));for _,u:=range plan.Pages{if !known[u]{fresh=append(fresh,u)}}
  var hints discovery.RouteHints
  if len(fresh)>0{hints,err=routeHints(ctx,tx,l.OriginID,l.PolicyVersion);if err!=nil{return err}}
  fresh=hints.LimitNoise(hints.Order(fresh))
  if s.BatchDiscovery{n,err:=admitPagesBatchWithHints(ctx,tx,l.OriginID,origin,fresh,hints);if err!=nil{return err};inserted+=n}else{
  for _,u:=range fresh{
   hash:=sha256.Sum256([]byte(u));var id int64
   e=tx.QueryRowContext(ctx,AdmitSQL,l.OriginID,u,hash[:],hints.Priority(u),time.Now().UTC()).Scan(&id)
   if errors.Is(e,sql.ErrNoRows){continue};if e!=nil{return e};inserted++
  }
  }
  }
  // Existing/duplicate/capacity-skipped jobs conservatively mark partial.
  partial:=plan.Partial||inserted<len(plan.Pages)+len(plan.Maps)
  if !plan.ProductFeed{delay=progressiveSitemapDelay(plan.More,inserted,len(plan.Pages)+len(plan.Maps))}
  if _,e=tx.ExecContext(ctx,"UPDATE crawl.jobs SET sitemap_entries=$2,sitemap_partial=$3,sitemap_checked_at=clock_timestamp() WHERE id=$1",l.ID,plan.Entries,partial);e!=nil{return e}
 }else{
  p,e:=crawlpolicy.PlanObservation(string(o.Outcome),attempts);if e!=nil{return e}
  if p.Hide&&ownerSubmitted{if _,e=tx.ExecContext(ctx,"DELETE FROM crawl.product_offers WHERE feed_job_id=$1 AND origin_id=$2",l.ID,l.OriginID);e!=nil{return e}}
  if p.Hide&&(!robots||o.Outcome==crawlrun.Denied&&page||o.Outcome!=crawlrun.Denied&&!page){return ErrLease}
  delay=p.Delay
  if p.Retry{nextAttempts=attempts;state="queued";if o.Outcome==crawlrun.BudgetDeferred||o.Outcome==crawlrun.PacingDeferred{nextAttempts--}else if attempts>=5{state="failed"}}
 }
 var done int64
 e=tx.QueryRowContext(ctx,`UPDATE crawl.jobs SET state=$4,attempts=$5,due_at=clock_timestamp()+($6::bigint*interval '1 second'),lease_token=NULL,lease_until=NULL
 WHERE id=$1 AND generation=$2 AND lease_token=$3::uuid AND state='leased' AND lease_until>clock_timestamp() RETURNING id`,l.ID,l.Generation,l.Token,state,nextAttempts,int64(delay/time.Second)).Scan(&done)
 if e!=nil{return e};if e=tx.Commit();e!=nil{return e};return parseErr
}
