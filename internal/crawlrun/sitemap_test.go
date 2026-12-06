package crawlrun
import (
 "context"
 "testing"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)
func TestSitemapLease(t *testing.T){
 for _,deny:=range []bool{false,true}{
  l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"lease",URL:"https://example.org/map.xml",Until:time.Now().Add(30*time.Second),SitemapDepth:1}
  calls:=0;permits:=0
  a:=authorityFunc(func(context.Context,Lease,Purpose,string)error{permits++;return nil})
  r,e:=NewDelegated(a,remoteFunc(func(_ context.Context,u string,k fetch.Kind)(fetch.Result,error){
   calls++;if calls==1{if k!=fetch.Robots{t.Fatal(k)};body:="User-agent: *";if deny{body+="\nDisallow: /map.xml"};return fetch.Result{URL:u,Status:200,Body:[]byte(body)},nil}
   if k!=fetch.Sitemap{t.Fatal("not XML fetch",k)};return fetch.Result{URL:u,Status:200,Body:[]byte("<urlset/>")},nil
  }));if e!=nil{t.Fatal(e)}
  got,e:=r.Run(context.Background(),l,"","");if e!=nil||calls!=permits{t.Fatal(got,e,calls,permits)}
  if deny{if got.Outcome!=Denied||calls!=1{t.Fatal(got,calls)}}else if got.Outcome!=Candidate||calls!=2{t.Fatal(got,calls)}
 }
}
