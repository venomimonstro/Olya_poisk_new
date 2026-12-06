package workspaceweb

import (
 "context"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/webmaster"
)
const own="11111111-1111-4111-8111-111111111111"
const other="22222222-2222-4222-8222-222222222222"
const challenge="33333333-3333-4333-8333-333333333333"

type fakeStore struct{role string;issued,verified,created int;lastProject string}
func(f *fakeStore)Projects(context.Context,string)([]webmaster.Project,error){return []webmaster.Project{{ID:own,Name:"<script>alert(1)</script>",Role:f.role}},nil}
func(f *fakeStore)CreateProject(context.Context,string,string)(string,error){f.created++;return own,nil}
func(f *fakeStore)Properties(_ context.Context,_ string,p string)([]webmaster.Property,error){f.lastProject=p;return nil,nil}
func(f *fakeStore)Issue(_ context.Context,_ string,p,raw string,m webmaster.Method)(webmaster.Issued,error){
 f.issued++;f.lastProject=p
 return webmaster.Issued{PropertyID:own,ChallengeID:challenge,Origin:"https://example.org",Token:"oly-verification=example",Method:m},nil
}
func(f *fakeStore)Verify(_ context.Context,_ string,p,id string,_ webmaster.TXTResolver,_ webmaster.FileGetter)(string,error){
 f.verified++;f.lastProject=p;return own,nil
}
type fakeDNS struct{}
func(fakeDNS)LookupTXT(context.Context,string)([]string,error){return nil,nil}
func TestWorkspaceScope(t *testing.T){
 f:=&fakeStore{role:"owner"};h,e:=New(f,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 request:=func(method,path,origin string,v url.Values,authenticated bool)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,path,strings.NewReader(v.Encode()))
  if authenticated{r.AddCookie(&http.Cookie{Name:sessionName,Value:session})}
  r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
  r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("Origin",origin)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 if w:=request("GET","/workspace","",nil,false);w.Code!=303{t.Fatal("anonymous",w.Code)}
 if w:=request("GET","/workspace?project="+other,"",nil,true);w.Code!=403{t.Fatal("foreign project",w.Code)}
 w:=request("GET","/workspace?project="+own,"",nil,true)
 if w.Code!=200||strings.Contains(w.Body.String(),"<script>alert(1)</script>")||!strings.Contains(w.Body.String(),"aionet"){t.Fatal("escaping or brand",w.Code)}
 v:=url.Values{"csrf":{token},"project":{own},"origin":{"https://example.org"}}
 if w=request("POST","/workspace/issue","https://evil.example",v,true);w.Code!=403||f.issued!=0{t.Fatal("origin accepted")}
 v.Set("csrf","wrong")
 if w=request("POST","/workspace/issue","https://id.example.org",v,true);w.Code!=403||f.issued!=0{t.Fatal("CSRF accepted")}
 v.Set("csrf",token);v.Set("project",other)
 if w=request("POST","/workspace/issue","https://id.example.org",v,true);w.Code!=403||f.issued!=0{t.Fatal("foreign issue")}
 v.Set("project",own);f.role="viewer"
 if w=request("POST","/workspace/issue","https://id.example.org",v,true);w.Code!=403||f.issued!=0{t.Fatal("viewer issue")}
 f.role="owner"
 w=request("POST","/workspace/issue","https://id.example.org",v,true)
 if w.Code!=200||f.issued!=1||!strings.Contains(w.Body.String(),"_oly-verify.example.org")||!strings.Contains(w.Body.String(),"oly-verification=example"){t.Fatal("DNS instructions",w.Code)}
 v=url.Values{"csrf":{token},"project":{own},"challenge":{challenge}}
 w=request("POST","/workspace/verify","https://id.example.org",v,true)
 if w.Code!=200||f.verified!=1||f.lastProject!=own{t.Fatal("verification scope",w.Code)}
 v=url.Values{"csrf":{token},"name":{"new project"}}
 w=request("POST","/workspace/create","https://id.example.org",v,true)
 if w.Code!=303||f.created!=1||w.Header().Get("Location")!="/workspace?project="+own{t.Fatal("create",w.Code)}
}
