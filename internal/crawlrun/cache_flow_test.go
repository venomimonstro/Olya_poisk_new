package crawlrun

import (
 "context"
 "errors"
 "testing"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

type cachedAuthority struct{
 hit bool
 rules string
 loadError error
 reserved []Purpose
 saves int
}
func(a *cachedAuthority)Reserve(_ context.Context,_ Lease,p Purpose,_ string)error{a.reserved=append(a.reserved,p);return nil}
func(a *cachedAuthority)LoadRobots(_ context.Context,_ Lease)(fetch.Result,bool,error){return fetch.Result{URL:"https://example.org/robots.txt",Status:200,Body:[]byte(a.rules)},a.hit,a.loadError}
func(a *cachedAuthority)SaveRobots(_ context.Context,_ Lease,_ fetch.Result,_ time.Duration)error{a.saves++;return nil}
func TestRobotsCacheFlow(t *testing.T){
 for _,tc:=range []struct{name,rules string;hit,fail bool;want Outcome;fetches,saves int}{
  {"hit allowed","User-agent: *",true,false,Candidate,1,0},
  {"hit denied","User-agent: *\nDisallow: /page",true,false,Denied,0,0},
  {"miss","User-agent: *",false,false,Candidate,2,1},
  {"cache unavailable","",false,true,Retry,0,0},
 }{
  t.Run(tc.name,func(t *testing.T){
   a:=&cachedAuthority{hit:tc.hit,rules:tc.rules};if tc.fail{a.loadError=errors.New("offline")}
   calls:=0
   remote:=remoteFunc(func(_ context.Context,u string,k fetch.Kind)(fetch.Result,error){
    calls++;if k==fetch.Robots{return fetch.Result{URL:u,Status:200,Body:[]byte(tc.rules)},nil}
    return fetch.Result{URL:u,Status:200,Body:[]byte("<body>page</body>")},nil
   })
   r,e:=NewDelegated(a,remote);if e!=nil{t.Fatal(e)}
   l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"token",URL:"https://example.org/page",Until:time.Now().Add(30*time.Second)}
   got,e:=r.Run(context.Background(),l,"","")
   if got.Outcome!=tc.want||(e!=nil)!=tc.fail||calls!=tc.fetches||a.saves!=tc.saves||len(a.reserved)!=calls{t.Fatal(got,e,calls,a)}
  })
 }
}
