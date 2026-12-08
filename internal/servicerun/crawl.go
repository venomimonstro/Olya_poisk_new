package servicerun

import (
 "context"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
)

type Claimant interface{Claim(context.Context)(*crawlrun.Lease,error)}
type Discoverer interface{Discover(context.Context,crawlrun.Lease,int64,int64,[]string,[]string)(int,error)}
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
  l,e:=q.Claim(ctx);if e!=nil||l==nil{return false,e}
  j:=ingest.Job{ID:l.ID,OriginID:l.OriginID,Generation:l.Generation,OriginPolicyVersion:l.PolicyVersion,Token:l.Token,URL:l.URL}
  tag:=""
  if l.SitemapDepth==0{if loader,ok:=q.(ValidatorLoader);ok{tag,e=loader.LoadETag(ctx,*l);if e!=nil{return true,e}}}
  o,runErr:=r.Run(ctx,*l,tag,"")
  if ctx.Err()!=nil{return true,ctx.Err()}
  if errors.Is(runErr,crawlrun.ErrBudget){
   o=crawlrun.Observation{Outcome:crawlrun.BudgetDeferred,URL:l.URL}
   runErr=nil
  }else if errors.Is(runErr,crawlrun.ErrPacing){
   o=crawlrun.Observation{Outcome:crawlrun.PacingDeferred,URL:l.URL}
   runErr=nil
  }else if runErr!=nil{
   // Failed fetches must not manufacture a restriction or publish a body.
   o=crawlrun.Observation{Outcome:crawlrun.Retry,URL:l.URL}
  }
  if l.SitemapDepth>0{
   m,ok:=q.(SitemapCompleter);if !ok{return true,errors.New("sitemap completion unavailable")}
   return true,errors.Join(runErr,m.CompleteSitemap(ctx,*l,o))
  }
  result,e:=p.ProcessTrusted(ctx,j,o)
  if e==nil&&result.Receipt!=nil&&len(result.Links)+len(o.Sitemaps)>0{
   if d,ok:=q.(Discoverer);ok{
    _,e=d.Discover(ctx,*l,result.Receipt.DocumentID,result.Receipt.RevisionID,result.Links,o.Sitemaps)
   }
  }
  return true,errors.Join(runErr,e)
 }
}
func NewCrawlLoop(q Claimant,r Crawler,p Processor)(*Loop,error){
 if q==nil||r==nil||p==nil{return nil,errors.New("missing crawl loop dependency")}
 return NewLoop(Config{100*time.Millisecond,time.Second,27*time.Second,30*time.Second},CrawlStep(q,r,p))
}
