package workspaceweb

import (
 "context"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/webmaster"
)

type auditStore struct{reportStore; audits int}
func(s *auditStore) AuditURL(_ context.Context,_ string,project,property,raw string)(webmaster.SEOAudit,error){
 if project!=own||property!=challenge||raw!="https://example.org/a"{return webmaster.SEOAudit{},webmaster.ErrProof}
 s.audits++
 return webmaster.SEOAudit{URL:raw,Available:true,Title:"<script>alert(1)</script>",BodyBytes:1024,RevisionAt:time.Now()},nil
}
func TestSEOAuditHTTP(t *testing.T){
 s:=&auditStore{reportStore:reportStore{fakeStore:fakeStore{role:"seo"},confirmed:true}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 v:=url.Values{"csrf":{token},"project":{own},"property":{challenge},"url":{"https://example.org/a"}}
 request:=func(method,path,origin string,form url.Values)*httptest.ResponseRecorder{
 r:=httptest.NewRequest(method,path,strings.NewReader(form.Encode()))
 r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
 r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
 r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("Origin",origin)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 if w:=request("GET","/workspace?project="+own,"",nil);w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/audit"){t.Fatal(w.Code)}
 for _,tc:=range []struct{name,role,origin,key,value string;verified bool}{
 {"viewer","viewer","https://id.example.org","","",true},
 {"unverified","seo","https://id.example.org","","",false},
 {"foreign property","seo","https://id.example.org","property",other,true},
 {"csrf","seo","https://id.example.org","csrf","wrong",true},
 {"cross-origin","seo","https://evil.example","","",true},
 }{t.Run(tc.name,func(t *testing.T){
 s.role,s.confirmed=tc.role,tc.verified
 form:=url.Values{};for k,vs:=range v{form[k]=append([]string(nil),vs...)}
 if tc.key!=""{form.Set(tc.key,tc.value)}
 w:=request("POST","/workspace/audit",tc.origin,form)
 if w.Code!=403||s.audits!=0{t.Fatal(w.Code,s.audits)}
 })}
 s.role,s.confirmed="seo",true
 w:=request("POST","/workspace/audit","https://id.example.org",v)
 if w.Code!=200||s.audits!=1||!strings.Contains(w.Body.String(),"SEO-аудит страницы")||strings.Contains(w.Body.String(),"<script>alert(1)</script>")||!strings.Contains(w.Body.String(),"&lt;script&gt;"){t.Fatal(w.Code,s.audits,w.Body.String())}
 if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("cache header")}
}
