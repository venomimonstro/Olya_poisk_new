package servicerun

import (
 "context"
 "testing"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
)
type rootSitemapQueue struct{claimFunc;calls int}
func(q *rootSitemapQueue)DiscoverRootSitemaps(_ context.Context,_ crawlrun.Lease,_ crawlrun.Observation,_ crawlrun.Outcome)(int,error){q.calls++;return 1,nil}
func TestRootSitemapDiscoveryAfterCompletion(t *testing.T){
 for _,v:=range []struct{observed,result crawlrun.Outcome;status int;want int}{
  {crawlrun.Denied,crawlrun.Denied,0,1},
  {crawlrun.Missing,crawlrun.Missing,404,1},
  {crawlrun.Candidate,crawlrun.Restricted,200,1},
  {crawlrun.Candidate,crawlrun.QualityRejected,200,0},
  {crawlrun.Retry,crawlrun.Retry,503,0},
 }{
  l:=crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"token",URL:"https://example.org/",Until:time.Now().Add(30*time.Second)}
  q:=&rootSitemapQueue{claimFunc:func(context.Context)(*crawlrun.Lease,error){return &l,nil}}
  r:=runFunc(func(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error){
   return crawlrun.Observation{Outcome:v.observed,URL:l.URL,Status:v.status,Sitemaps:[]string{"https://example.org/sitemap.xml"}},nil
  })
  p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){return ingest.ProcessResult{Outcome:v.result},nil})
  worked,e:=CrawlStep(q,r,p)(context.Background())
  if e!=nil||!worked||q.calls!=v.want{t.Fatal(v,worked,q.calls,e)}
 }
}
