package servicerun

import (
 "context"
 "errors"
 "log"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetchrpc"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
)

type Claimant interface{Claim(context.Context)(*crawlrun.Lease,error)}
type Discoverer interface{Discover(context.Context,crawlrun.Lease,int64,int64,[]string,[]string)(int,error)}
type RootSitemapDiscoverer interface{DiscoverRootSitemaps(context.Context,crawlrun.Lease,crawlrun.Observation,crawlrun.Outcome)(int,error)}
type SitemapCompleter interface{CompleteSitemap(context.Context,crawlrun.Lease,crawlrun.Observation)error}
type ValidatorLoader interface{LoadETag(context.Context,crawlrun.Lease)(string,error)}
type Crawler interface{Run(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error)}
type Processor interface{ProcessTrusted(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error)}

// CrawlStep orchestrates only a lease issued by the trusted scheduler.
// The network fetch process cannot call this function or submit observations.
// The caller supplies the dedicated isolated fetch transport.
func CrawlStep(q Claimant,r Crawler,p Processor) Step{
 return func(ctx context.Context)(bool,error){
  if q==nil||r==nil||p==nil{return false,errors.New("crawl dependencies unavailable")}
  l,e:=q.Claim(ctx);if e!=nil{logCrawlFailure("claim",0,0,e);return false,e};if l==nil{return false,nil}
  j:=ingest.Job{ID:l.ID,OriginID:l.OriginID,Generation:l.Generation,OriginPolicyVersion:l.PolicyVersion,Token:l.Token,URL:l.URL}
  tag:=""
  if l.SitemapDepth==0{if loader,ok:=q.(ValidatorLoader);ok{tag,e=loader.LoadETag(ctx,*l);if e!=nil{logCrawlFailure("etag",l.ID,l.OriginID,e);return true,e}}}
  o,runErr:=r.Run(ctx,*l,tag,"")
  if ctx.Err()!=nil{return true,ctx.Err()}
  if errors.Is(runErr,crawlrun.ErrBudget){
   o=crawlrun.Observation{Outcome:crawlrun.BudgetDeferred,URL:l.URL}
   runErr=nil
  }else if errors.Is(runErr,crawlrun.ErrPacing){
   o=crawlrun.Observation{Outcome:crawlrun.PacingDeferred,URL:l.URL}
   runErr=nil
  }else if runErr!=nil{
   logCrawlFailure("fetch",l.ID,l.OriginID,runErr)
   // Failed fetches must not manufacture a restriction or publish a body.
   o=crawlrun.Observation{Outcome:crawlrun.Retry,URL:l.URL}
  }
  if l.SitemapDepth>0{
   m,ok:=q.(SitemapCompleter);if !ok{return true,errors.New("sitemap completion unavailable")}
   e=m.CompleteSitemap(ctx,*l,o);if e!=nil{logCrawlFailure("sitemap",l.ID,l.OriginID,e)}else{log.Printf("crawl job=%d source=%d sitemap outcome=%s HTTP=%d",l.ID,l.OriginID,o.Outcome,o.Status)}
   if e==nil&&errors.Is(runErr,fetchrpc.ErrOriginFetch){return true,nil}
   return true,errors.Join(runErr,e)
  }
  result,e:=p.ProcessTrusted(ctx,j,o)
  if e!=nil{logCrawlFailure("ingest",l.ID,l.OriginID,e)}else{outcome:=result.Outcome;if outcome==""{outcome=o.Outcome};log.Printf("crawl job=%d source=%d outcome=%s HTTP=%d document_committed=%t quality_reason=%s",l.ID,l.OriginID,outcome,o.Status,result.Receipt!=nil,result.QualityReason)}
  if e==nil&&result.Receipt!=nil&&len(result.Links)+len(o.Sitemaps)>0{
   if d,ok:=q.(Discoverer);ok{
    n,err:=d.Discover(ctx,*l,result.Receipt.DocumentID,result.Receipt.RevisionID,result.Links,o.Sitemaps);e=err
    if e!=nil{logCrawlFailure("discovery",l.ID,l.OriginID,e)}else{log.Printf("crawl job=%d source=%d discovered=%d",l.ID,l.OriginID,n)}
   }
  }
  if e==nil&&runErr==nil&&result.Receipt==nil&&len(o.Sitemaps)>0&&crawlrun.RootSitemapEligible(*l,o,result.Outcome){
   if d,ok:=q.(RootSitemapDiscoverer);ok{
    n,err:=d.DiscoverRootSitemaps(ctx,*l,o,result.Outcome);e=err
    if e!=nil{logCrawlFailure("root_sitemap_discovery",l.ID,l.OriginID,e)}else{log.Printf("crawl job=%d source=%d root_sitemaps=%d",l.ID,l.OriginID,n)}
   }
  }
  if e==nil&&errors.Is(runErr,fetchrpc.ErrOriginFetch){return true,nil}
  return true,errors.Join(runErr,e)
 }
}
func NewCrawlLoop(q Claimant,r Crawler,p Processor)(*Loop,error){
 if q==nil||r==nil||p==nil{return nil,errors.New("missing crawl loop dependency")}
 return NewLoop(Config{100*time.Millisecond,time.Second,27*time.Second,30*time.Second},CrawlStep(q,r,p))
}

func logCrawlFailure(stage string,job,origin int64,e error){
 code:="operation_failed";var state interface{SQLState() string}
 switch{case errors.Is(e,context.DeadlineExceeded):code="timeout";case errors.Is(e,context.Canceled):code="cancelled";case errors.As(e,&state):code="postgres:"+state.SQLState();case errors.Is(e,fetchrpc.ErrOriginFetch):code="origin_fetch_failed";case errors.Is(e,fetchrpc.ErrRPC):code="private_fetch_rpc";case errors.Is(e,crawlrun.ErrRobotsUnavailable):code="robots_unavailable";case errors.Is(e,ingest.ErrRejected):code="ingest_rejected"}
 log.Printf("crawl stage=%s job=%d source=%d error=%s",stage,job,origin,code)
}
