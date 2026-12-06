package crawlrun
import("context";"net/http";"net/url";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/fetch")
type authorityFunc func(context.Context,Lease,Purpose,string)error
func(f authorityFunc)Reserve(c context.Context,l Lease,p Purpose,s string)error{return f(c,l,p,s)}
type getterFunc func(context.Context,string,string,string,fetch.Kind)(fetch.Result,error)
func(f getterFunc)GetKind(c context.Context,u,e,m string,k fetch.Kind)(fetch.Result,error){return f(c,u,e,m,k)}
func TestRunnerOutcomes(t *testing.T){
 for _,tc:=range []struct{name,robots string;robotsStatus,status int;tag string;want Outcome;calls int;fail bool}{
  {"candidate","User-agent: *",200,200,"",Candidate,2,false},
  {"blocked","User-agent: *\nDisallow: /page",200,200,"",Denied,1,false},
  {"robots error","",503,200,"",Retry,1,true},
  {"noindex","",404,200,"noindex",Restricted,2,false},
  {"gone","",404,410,"",Gone,2,false},
  {"304","",404,304,"",NotModified,2,false},
  {"restricted 304","",404,304,"nosnippet",Restricted,2,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   l:=Lease{1,2,3,4,"test-lease","https://example.org/page",time.Now().Add(30*time.Second),0}
   calls:=0
   r:=&Runner{authority:authorityFunc(func(_ context.Context,_ Lease,p Purpose,s string)error{calls++;return nil})}
   r.makeClient=func(g fetch.Gate)(getter,error){return getterFunc(func(c context.Context,s,e,m string,k fetch.Kind)(fetch.Result,error){
    u,_:=url.Parse(s);if err:=g(c,u);err!=nil{return fetch.Result{},err}
    if k==fetch.Robots{return fetch.Result{URL:s,Status:tc.robotsStatus,Body:[]byte(tc.robots)},nil}
    return fetch.Result{URL:s,Status:tc.status,Header:http.Header{"X-Robots-Tag":{tc.tag}},Body:[]byte("<html>test</html>")},nil
   }),nil}
   got,e:=r.Run(context.Background(),l,"","")
   if got.Outcome!=tc.want||calls!=tc.calls||(e!=nil)!=tc.fail{t.Fatal(got.Outcome,calls,e)}
   if got.Outcome!=Candidate&&len(got.Body)!=0{t.Fatal("unapproved body returned")}
  })
 }
}
