package servicerun

import (
 "context"
 "errors"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
)
type tagQueue struct{mapQueue;loads int;err error}
func(q *tagQueue)LoadETag(_ context.Context,l crawlrun.Lease)(string,error){q.loads++;if l!=q.lease{return "",errors.New("wrong lease")};return `"v1"`,q.err}
func TestCrawlStepValidatorScope(t *testing.T){
 for _,tc:=range []struct{depth,loads,runs int;err error}{{0,1,1,nil},{1,0,1,nil},{0,1,0,errors.New("DB offline")}}{
  q:=&tagQueue{mapQueue:mapQueue{lease:crawlrun.Lease{ID:1,URL:"https://example.org/",SitemapDepth:tc.depth}},err:tc.err};runs:=0
  r:=runFunc(func(_ context.Context,l crawlrun.Lease,tag,modified string)(crawlrun.Observation,error){runs++;if modified!=""||tc.depth==0&&tag!=`"v1"`||tc.depth!=0&&tag!=""{t.Fatal(tag,modified)};return crawlrun.Observation{URL:l.URL,Outcome:crawlrun.Candidate,Status:200},nil})
  p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){return ingest.ProcessResult{},nil})
  worked,e:=CrawlStep(q,r,p)(context.Background());if !worked||!errors.Is(e,tc.err)||q.loads!=tc.loads||runs!=tc.runs{t.Fatal(tc,worked,e,q.loads,runs)}
 }
}
