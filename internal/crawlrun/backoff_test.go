package crawlrun

import (
 "context"
 "errors"
 "net/http"
 "testing"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

type backoffAuthority struct{permits []Purpose;deferred Purpose;delay time.Duration;fail bool}
func(a *backoffAuthority)Reserve(_ context.Context,_ Lease,p Purpose,_ string)error{a.permits=append(a.permits,p);return nil}
func(a *backoffAuthority)DeferOrigin(_ context.Context,_ Lease,p Purpose,d time.Duration)error{
 if len(a.permits)==0||a.permits[len(a.permits)-1]!=p||a.deferred!=""{return errors.New("cooldown without permit")}
 a.deferred=p;a.delay=d;if a.fail{return errors.New("database unavailable")};return nil
}
func TestRunnerOriginBackoff(t *testing.T){
 for _,tc:=range []struct{robots,page int;want Purpose;calls int;fail,wantErr bool}{
  {429,200,Robots,1,false,true},{200,503,Page,2,false,false},
  {200,429,Page,2,true,true},{200,200,"",2,false,false},
 }{
  a:=&backoffAuthority{fail:tc.fail};calls:=0
  r,e:=NewDelegated(a,remoteFunc(func(_ context.Context,u string,k fetch.Kind)(fetch.Result,error){
   calls++;s:=tc.page;if k==fetch.Robots{s=tc.robots}
   h:=http.Header{"Retry-After":{"3600"}};var body []byte;if s==200{body=[]byte("User-agent: *")}
   return fetch.Result{URL:u,Status:s,Header:h,Body:body},nil
  }));if e!=nil{t.Fatal(e)}
  l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"lease",URL:"https://example.org/page",Until:time.Now().Add(30*time.Second)}
  got,e:=r.Run(context.Background(),l,"","");if (e!=nil)!=tc.wantErr||calls!=tc.calls||a.deferred!=tc.want{t.Fatal(tc,got,e,a)}
  if tc.want!=""&&(a.delay!=time.Hour||got.Outcome!=Retry||len(got.Body)!=0){t.Fatal(got,a.delay)}
 }
}

func TestRobotsTransportFailurePausesOnlyOrigin(t *testing.T){
 for _,tc:=range []struct{err error;fail bool;want Purpose}{
  {fetch.ErrOriginUnavailable,false,Robots},
  {fetch.ErrOriginUnavailable,true,Robots},
  {errors.New("private transport failure"),false,""},
 }{
  a:=&backoffAuthority{fail:tc.fail};calls:=0
  r,e:=NewDelegated(a,remoteFunc(func(_ context.Context,_ string,k fetch.Kind)(fetch.Result,error){
   calls++;if k!=fetch.Robots{t.Fatal("page requested without robots")};return fetch.Result{},tc.err
  }));if e!=nil{t.Fatal(e)}
  l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"lease",URL:"https://example.org/page",Until:time.Now().Add(30*time.Second)}
  got,e:=r.Run(context.Background(),l,"","")
  if e==nil||calls!=1||a.deferred!=tc.want||got.Outcome!=Retry||len(got.Body)!=0{t.Fatal(tc,got,e,a)}
  if tc.want!=""&&a.delay!=15*time.Minute{t.Fatal(a.delay)}
  if tc.fail&&errors.Is(e,fetch.ErrOriginUnavailable){t.Fatal("persistence failure must not be swallowed")}
 }
}
