package servicerun

import (
 "context"
 "errors"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetchrpc"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
)
type mapQueue struct{lease crawlrun.Lease;completed,discovered int;observation crawlrun.Observation;maps []string;doc,rev int64}
func(q *mapQueue)Claim(context.Context)(*crawlrun.Lease,error){return &q.lease,nil}
func(q *mapQueue)CompleteSitemap(_ context.Context,l crawlrun.Lease,o crawlrun.Observation)error{
 if l!=q.lease{return errors.New("wrong lease")};q.completed++;q.observation=o;return nil
}
func(q *mapQueue)Discover(_ context.Context,l crawlrun.Lease,doc,rev int64,links,maps []string)(int,error){
 if l!=q.lease{return 0,errors.New("wrong lease")};q.discovered++;q.maps=maps;q.doc=doc;q.rev=rev;return len(links)+len(maps),nil
}
func TestCrawlStepSitemapRouting(t *testing.T){
 for _,tc:=range []struct{name string;err error;want crawlrun.Outcome;fail bool}{
  {"success",nil,crawlrun.Candidate,false},{"budget",crawlrun.ErrBudget,crawlrun.BudgetDeferred,false},{"fetch failure",errors.New("fetch"),crawlrun.Retry,true},{"origin failure",fetchrpc.ErrOriginFetch,crawlrun.Retry,false},
 }{t.Run(tc.name,func(t *testing.T){
  q:=&mapQueue{lease:crawlrun.Lease{ID:1,URL:"https://example.org/sitemap.xml",SitemapDepth:1}}
  r:=runFunc(func(_ context.Context,l crawlrun.Lease,_,_ string)(crawlrun.Observation,error){return crawlrun.Observation{URL:l.URL,Outcome:crawlrun.Candidate,Status:200,Body:[]byte("<urlset/>")},tc.err})
  p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){t.Fatal("XML reached HTML ingestion");return ingest.ProcessResult{},nil})
  worked,e:=CrawlStep(q,r,p)(context.Background())
  if !worked||(e!=nil)!=tc.fail||q.completed!=1||q.discovered!=0||q.observation.Outcome!=tc.want{t.Fatal(worked,e,q)}
  if tc.err!=nil&&len(q.observation.Body)!=0{t.Fatal("failed fetch body retained")}
 })}
}
func TestCrawlStepRobotsDiscovery(t *testing.T){
 q:=&mapQueue{lease:crawlrun.Lease{ID:1,URL:"https://example.org/"}}
 r:=runFunc(func(_ context.Context,l crawlrun.Lease,_,_ string)(crawlrun.Observation,error){return crawlrun.Observation{URL:l.URL,Outcome:crawlrun.Candidate,Status:200,Sitemaps:[]string{"https://example.org/sitemap.xml"}},nil})
 p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){return ingest.ProcessResult{Receipt:&ingest.Receipt{DocumentID:11,RevisionID:22}},nil})
 worked,e:=CrawlStep(q,r,p)(context.Background());if !worked||e!=nil||q.completed!=0||q.discovered!=1||len(q.maps)!=1||q.doc!=11||q.rev!=22{t.Fatal(worked,e,q)}
}
