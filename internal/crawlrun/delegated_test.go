package crawlrun

import (
 "context"
 "errors"
 "testing"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

type remoteFunc func(context.Context,string,fetch.Kind)(fetch.Result,error)
func(f remoteFunc)Fetch(c context.Context,u string,k fetch.Kind)(fetch.Result,error){return f(c,u,k)}

func TestDelegatedPermitOrdering(t *testing.T){
 for _,tc:=range []struct{name,robots string;rejectPage bool;want Outcome;fetches int}{
  {"allowed","User-agent: *",false,Candidate,2},
  {"robots deny","User-agent: *\nDisallow: /page",false,Denied,1},
  {"permit denied","User-agent: *",true,Retry,1},
 }{
  t.Run(tc.name,func(t *testing.T){
   l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"lease",URL:"https://example.org/page",Until:time.Now().Add(30*time.Second)}
   permits:=map[string]bool{};fetches:=0
   a:=authorityFunc(func(_ context.Context,_ Lease,p Purpose,u string)error{
    if p==Page&&tc.rejectPage{return errors.New("permit denied")}
    permits[u]=true;return nil
   })
   remote:=remoteFunc(func(_ context.Context,u string,k fetch.Kind)(fetch.Result,error){
    if !permits[u]{t.Fatal("fetch without permit")};delete(permits,u);fetches++
    if k==fetch.Robots{return fetch.Result{URL:u,Status:200,Body:[]byte(tc.robots)},nil}
    return fetch.Result{URL:u,Status:200,Body:[]byte("<body>page</body>")},nil
   })
   r,e:=NewDelegated(a,remote);if e!=nil{t.Fatal(e)}
   got,e:=r.Run(context.Background(),l,"","")
   if got.Outcome!=tc.want||fetches!=tc.fetches||(e!=nil)!=tc.rejectPage{t.Fatal(got,fetches,e)}
  })
 }
}
