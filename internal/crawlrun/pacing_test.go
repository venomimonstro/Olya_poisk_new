package crawlrun

import(
 "context"
 "errors"
 "testing"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)
type pacedAuthority struct{cachedAuthority;delay time.Duration;fail bool}
func(a *pacedAuthority) ApplyRobotsDelay(_ context.Context,_ Lease,d time.Duration)error{a.delay=d;if a.fail{return ErrPacing};return nil}
func TestRunnerPacingBeforePage(t *testing.T){
 for _,fail:=range []bool{false,true}{
  a:=&pacedAuthority{cachedAuthority:cachedAuthority{hit:true,rules:"User-agent: *\nCrawl-delay: 2.1\n"},fail:fail}
  calls:=0
  r,e:=NewDelegated(a,remoteFunc(func(_ context.Context,u string,k fetch.Kind)(fetch.Result,error){calls++;return fetch.Result{URL:u,Status:200,Body:[]byte("page")},nil}))
  if e!=nil{t.Fatal(e)}
  l:=Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"lease",URL:"https://example.org/page",Until:time.Now().Add(30*time.Second)}
  got,e:=r.Run(context.Background(),l,"","")
  if a.delay!=3*time.Second||fail&&(!errors.Is(e,ErrPacing)||calls!=0)||!fail&&(e!=nil||calls!=1||got.Outcome!=Candidate){t.Fatal(got,e,calls,a)}
 }
}
