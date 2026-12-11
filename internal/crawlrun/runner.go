// Package crawlrun orchestrates a single leased crawl task without DB access.
// A result is an observation, never a permission to publish.
package crawlrun

import (
 "context"
 "errors"
 "net/http"
 "net/netip"
 "net/url"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

type Lease struct {
 ID,OriginID,Generation,PolicyVersion int64
 Token,URL string
 Until time.Time
 SitemapDepth int // zero for HTML; 1..3 for sitemap jobs
}
type Purpose string
const (
 Robots Purpose="robots"
 Page Purpose="page"
)
// Authority must revalidate the lease, policy and shared request budgets for
// every operation. It runs in the data plane via a scoped service contract.
type Authority interface {
 Reserve(context.Context,Lease,Purpose,string)error
}
// OriginDeferrer persists a bounded host-wide delay on a live lease.
// Production authorities implement this independently of the fetch agent.
type OriginDeferrer interface{DeferOrigin(context.Context,Lease,Purpose,time.Duration)error}
func(r *Runner) deferOrigin(ctx context.Context,l Lease,p Purpose,status int,h http.Header)error{
 delay:=crawlpolicy.OriginBackoff(status,p==Robots,h,time.Now())
 if delay==0{return nil};if a,ok:=r.authority.(OriginDeferrer);ok{return a.DeferOrigin(ctx,l,p,delay)};return nil
}
// ErrBudget indicates a normal scheduling deferral, not an unsuccessful fetch.
var ErrBudget=errors.New("crawl daily budget exhausted")
var ErrRobotsUnavailable=errors.New("robots policy unavailable")
var ErrPacing=errors.New("crawl origin pacing deferral")
// RobotsPacer persists a current lease-bound voluntary robots delay.
type RobotsPacer interface{ApplyRobotsDelay(context.Context,Lease,time.Duration)error}

type Outcome string
const (
 Candidate Outcome="candidate"
 Retry Outcome="retry"
 BudgetDeferred Outcome="budget_deferred"
 PacingDeferred Outcome="pacing_deferred"
 Denied Outcome="denied"
 NotModified Outcome="not_modified"
 Gone Outcome="gone"
 Missing Outcome="missing"
 Restricted Outcome="restricted"
 // QualityRejected is emitted only by trusted ingestion, never by fetch.
 QualityRejected Outcome="quality_rejected"
)
type Observation struct {
 Outcome Outcome
 URL string
 Status int
 Header http.Header
 Body []byte
 Sitemaps []string
 RequestETag string // actual page request validator, not a response claim
}
// The factory is private so production calls always use the pinned transport.
type getter interface{GetKind(context.Context,string,string,string,fetch.Kind)(fetch.Result,error)}
type factory func(fetch.Gate)(getter,error)
type Runner struct {
 authority Authority
 makeClient factory
}
func New(authority Authority,blocked []netip.Prefix)(*Runner,error){
 if authority==nil{return nil,errors.New("missing crawl authority")}
 blocked=append([]netip.Prefix(nil),blocked...)
 return &Runner{authority,func(g fetch.Gate)(getter,error){return fetch.NewClient(blocked,g)}},nil
}
func(r *Runner) Run(ctx context.Context,l Lease,etag,modified string)(Observation,error){
 out:=Observation{Outcome:Retry,URL:l.URL}
 if r==nil||r.authority==nil||r.makeClient==nil||l.ID<=0||l.OriginID<=0||l.Generation<=0||l.PolicyVersion<=0||l.Token==""||l.SitemapDepth<0||l.SitemapDepth>3{return out,errors.New("invalid crawl lease")}
 n,e:=registry.Normalize(l.URL);if e!=nil||n!=l.URL{return out,errors.New("invalid leased URL")}
 u,e:=url.Parse(n);if e!=nil{return out,e}
 origin:=u.Scheme+"://"+u.Host
 robotsURL:=origin+"/robots.txt"
 if l.URL==robotsURL{return out,errors.New("reserved robots URL")}
 deadline:=time.Now().Add(20*time.Second)
 if d:=l.Until.Add(-3*time.Second);d.Before(deadline){deadline=d}
 if time.Until(deadline)<=0{return out,errors.New("lease expires too soon")}
 ctx,cancel:=context.WithDeadline(ctx,deadline);defer cancel()
 // Exact URL gates deliberately reject redirects. Alias discovery and
 // cross-origin redirect handling need separate leases and policy decisions.
 exact:=func(p Purpose,expected string)fetch.Gate{
  return func(c context.Context,target *url.URL)error{
   if target==nil||target.String()!=expected{return errors.New("redirect outside leased operation")}
   return r.authority.Reserve(c,l,p,expected)
  }
 }
 var rob fetch.Result
 var cached bool
 cache,hasCache:=r.authority.(RobotsCache)
 if hasCache{
  rob,cached,e=cache.LoadRobots(ctx,l);if e!=nil{return out,e}
 }
 if !cached{
  rc,err:=r.makeClient(exact(Robots,robotsURL));if err!=nil{return out,err}
  rob,e=rc.GetKind(ctx,robotsURL,"","",fetch.Robots);if e!=nil{
    // A failed robots bootstrap affects every URL on this exact origin.
    // Never infer permission from failure. Do not pause on DB/permit errors.
    if errors.Is(e,fetch.ErrOriginUnavailable)&&ctx.Err()==nil{
     if a,ok:=r.authority.(OriginDeferrer);ok{
      if err:=a.DeferOrigin(ctx,l,Robots,15*time.Minute);err!=nil{return out,err}
     }
    }
    return out,e
   }
 }
 if rob.URL!=robotsURL{return out,errors.New("robots URL mismatch")}
 var rules *crawlpolicy.Robots
 switch crawlpolicy.RobotsHTTP(rob.Status){
 case crawlpolicy.RobotsParse:
  rules,e=crawlpolicy.ParseRobots(rob.Body,"OLYBot");if e!=nil{return out,e}
 case crawlpolicy.RobotsAbsent:
  rules,e=crawlpolicy.ParseRobots(nil,"OLYBot");if e!=nil{return out,e}
 default:
  if e=r.deferOrigin(ctx,l,Robots,rob.Status,rob.Header);e!=nil{return out,e}
  return out,ErrRobotsUnavailable
 }
 if hasCache&&!cached{
  if ttl:=cacheLifetime(rob);ttl>0{
   if e=cache.SaveRobots(ctx,l,rob,ttl);e!=nil{return out,e}
  }
 }
 if a,ok:=r.authority.(RobotsPacer);ok{
  if e=a.ApplyRobotsDelay(ctx,l,rules.CrawlDelay);e!=nil{return out,e}
 }else if rules.CrawlDelay>time.Second{return out,errors.New("robots crawl-delay authority unavailable")}
 out.Sitemaps=append([]string(nil),rules.Sitemaps...)
 allowed,e:=rules.Allowed(u);if e!=nil{return out,e}
 if !allowed{out.Outcome=Denied;return out,nil}
 pc,e:=r.makeClient(exact(Page,l.URL));if e!=nil{return out,e}
 kind:=fetch.Page;if l.SitemapDepth>0{kind=fetch.Sitemap}
 res,e:=pc.GetKind(ctx,l.URL,etag,modified,kind);if e!=nil{return out,e}
 if res.URL!=l.URL||ctx.Err()!=nil{return out,errors.New("page response outside valid lease")}
 out.Status=res.Status;out.Header=res.Header.Clone();out.RequestETag=etag
 if e=r.deferOrigin(ctx,l,Page,res.Status,res.Header);e!=nil{return out,e}
 switch res.Status{
 case 200:
  if restrictive(out.Header){out.Outcome=Restricted;return out,nil}
  out.Outcome=Candidate;out.Body=res.Body
 case 304:
  // Never interpret absent 304 headers as removal of old restrictions.
  if restrictive(out.Header){out.Outcome=Restricted}else{out.Outcome=NotModified}
 case 410:out.Outcome=Gone
 case 404:out.Outcome=Missing
 case 401,403:out.Outcome=Restricted
 default:out.Outcome=Retry
 }
 return out,nil
}
// Until policy fields are implemented, conservatively withhold documents
// with any recognized restriction, including agent-specific directives.
// HTML meta robots must be evaluated separately by the trusted parser.
func restrictive(h http.Header)bool{
 for _,v:=range h.Values("X-Robots-Tag"){
  for _,word:=range strings.FieldsFunc(strings.ToLower(v),func(r rune)bool{return r==','||r==':'||r==' '||r=='\t'||r=='\r'||r=='\n'}){
   switch word{case "noindex","none","nosnippet","noarchive","noai","noimageai","unavailable_after","max-snippet":return true}
  }
 }
 return false
}
