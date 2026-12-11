package servicerun
import("context";"errors";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/crawlrun";"github.com/venomimonstro/Olya_poisk_new/internal/fetchrpc";"github.com/venomimonstro/Olya_poisk_new/internal/ingest")
type claimFunc func(context.Context)(*crawlrun.Lease,error)
func(f claimFunc)Claim(c context.Context)(*crawlrun.Lease,error){return f(c)}
type runFunc func(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error)
func(f runFunc)Run(c context.Context,l crawlrun.Lease,e,m string)(crawlrun.Observation,error){return f(c,l,e,m)}
type processFunc func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error)
func(f processFunc)ProcessTrusted(c context.Context,j ingest.Job,o crawlrun.Observation)(ingest.ProcessResult,error){return f(c,j,o)}
func TestCrawlStepFailure(t *testing.T){
 l:=crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"token",URL:"https://example.org/",Until:time.Now().Add(30*time.Second)}
 q:=claimFunc(func(context.Context)(*crawlrun.Lease,error){return &l,nil})
 for _,failed:=range []bool{false,true}{
  r:=runFunc(func(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error){
   o:=crawlrun.Observation{Outcome:crawlrun.Candidate,URL:l.URL,Status:200,Body:[]byte("body")}
   if failed{return o,fetchrpc.ErrOriginFetch};return o,nil
  })
  called:=false
  p:=processFunc(func(_ context.Context,j ingest.Job,o crawlrun.Observation)(ingest.ProcessResult,error){
   called=true;if j.ID!=l.ID||j.Token!=l.Token||j.OriginPolicyVersion!=l.PolicyVersion{t.Fatal(j)}
   if failed&&(o.Outcome!=crawlrun.Retry||len(o.Body)!=0)||!failed&&o.Outcome!=crawlrun.Candidate{t.Fatal(o)}
   return ingest.ProcessResult{},nil
  })
  worked,e:=CrawlStep(q,r,p)(context.Background());if !worked||!called||e!=nil{t.Fatal(worked,called,e)}
 }
}

func TestCrawlStepPersistenceFailureStillBacksOff(t *testing.T){
 l:=crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"token",URL:"https://example.org/",Until:time.Now().Add(30*time.Second)}
 q:=claimFunc(func(context.Context)(*crawlrun.Lease,error){return &l,nil})
 r:=runFunc(func(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error){return crawlrun.Observation{},fetchrpc.ErrOriginFetch})
 dbErr:=errors.New("database failed")
 p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){return ingest.ProcessResult{},dbErr})
 worked,e:=CrawlStep(q,r,p)(context.Background());if !worked||!errors.Is(e,dbErr){t.Fatal(worked,e)}
}

func TestCrawlStepTransportFailureStillBacksOff(t *testing.T){
 l:=crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"token",URL:"https://example.org/",Until:time.Now().Add(30*time.Second)}
 q:=claimFunc(func(context.Context)(*crawlrun.Lease,error){return &l,nil})
 r:=runFunc(func(context.Context,crawlrun.Lease,string,string)(crawlrun.Observation,error){return crawlrun.Observation{},fetchrpc.ErrRPC})
 p:=processFunc(func(context.Context,ingest.Job,crawlrun.Observation)(ingest.ProcessResult,error){return ingest.ProcessResult{},nil})
 worked,e:=CrawlStep(q,r,p)(context.Background());if !worked||!errors.Is(e,fetchrpc.ErrRPC){t.Fatal(worked,e)}
}
