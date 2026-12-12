package websearch

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
func TestBetaEdge(t *testing.T){
 for _,tc:=range []struct{beta bool;path,marker string;want int}{
  {false,"/search","beta-v1",503},{true,"/search","beta-v1",204},{true,"/internal/search-stats","beta-v1",404},{true,"/workspace/ai","beta-v1",404},{true,"/readyz","beta-v1",404},{true,"/search","wrong",503},{false,"/search","",204},
 }{
  h:=EdgeGate(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)}),tc.beta)
  r:=httptest.NewRequest("GET",tc.path,nil);if tc.marker!=""{r.Header.Set(edgeHeader,tc.marker)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=tc.want{t.Fatal(tc,w.Code)}
 }
}
func TestPublicOptionsAndStats(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return nil,nil}))
 secret:=strings.Repeat("s",32)
 if e:=h.Configure(Options{Parallel:1,PortalOrigin:"https://id.example.org",StatsToken:secret});e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=private-query",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),`href="/account"`)||!strings.Contains(w.Body.String(),"https://id.example.org/workspace"){t.Fatal("local account navigation missing",w.Code)}
 h.slots<-struct{}{};w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=test",nil));<-h.slots
 if w.Code!=429{t.Fatal(w.Code)}
 for _,auth:=range []string{"",secret}{
  r:=httptest.NewRequest("GET","/internal/search-stats",nil);r.Header.Set("Authorization","Bearer "+auth)
  w=httptest.NewRecorder();h.StatsHandler().ServeHTTP(w,r)
  if auth==""&&w.Code!=403||auth!=""&&(w.Code!=200||!strings.Contains(w.Body.String(),"\"requests\":2")||!strings.Contains(w.Body.String(),"\"busy\":1")||strings.Contains(w.Body.String(),"private-query")||strings.Contains(w.Body.String(),secret)){t.Fatal(w.Code,w.Body.String())}
 }
 for _,p:=range []string{"/help","/about","/privacy"}{w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",p,nil));if w.Code!=200{t.Fatal(p,w.Code)}}
 if e:=h.Configure(Options{Parallel:1,PortalOrigin:"https://example.org@evil.example"});e==nil{t.Fatal("unsafe link")}
}
func TestCSSConditional(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){t.Fatal("asset search");return nil,nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/assets/search.css",nil));tag:=w.Header().Get("ETag")
 if w.Code!=200||tag==""{t.Fatal(w.Code,tag)}
 r:=httptest.NewRequest("GET","/assets/search.css",nil);r.Header.Set("If-None-Match",tag);w=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=304||w.Body.Len()!=0{t.Fatal(w.Code)}
}

func TestAskDraftRoute(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){t.Fatal("draft must not invoke search");return nil,nil}))
 req:=httptest.NewRequest("GET","/ask?q=test",nil)
 w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=404{t.Fatal(w.Code)}
 if e:=h.Configure(Options{Parallel:1,AIOrigin:"https://id.example.org"});e!=nil{t.Fatal(e)}
 w=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=303||w.Header().Get("Location")!="https://id.example.org/workspace/ai?q=test"||w.Header().Get("Cache-Control")!="no-store"{t.Fatal(w.Code,w.Header())}
 for _,path:=range []string{"/ask?q=a&q=b","/ask?q=OR","/ask?q=test&next=https://evil.example"}{
  w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",path,nil));if w.Code!=400{t.Fatal(path,w.Code)}
 }
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"formaction=\"/ask\""){t.Fatal(w.Code,w.Body.String())}
}
