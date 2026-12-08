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

type refreshMapStore struct{reportStore; refreshes int}
func(s *refreshMapStore) Sitemaps(context.Context,string,string,string)([]webmaster.SitemapRow,error){
 return []webmaster.SitemapRow{{URL:"https://example.org/sitemap.xml.gz",Queue:"done",Depth:1,DueAt:time.Now()}},nil
}
func(s *refreshMapStore) RequestSitemapRefresh(_ context.Context,_ string,project,property,raw string)(string,error){
 if project!=own||property!=challenge||raw!="https://example.org/sitemap.xml.gz"{return "",webmaster.ErrProof}
 s.refreshes++;return "scheduled",nil
}
func TestSitemapRefreshHTTP(t *testing.T){
 s:=&refreshMapStore{reportStore:reportStore{fakeStore:fakeStore{role:"owner"},confirmed:true}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 v:=url.Values{"csrf":{token},"project":{own},"property":{challenge},"url":{"https://example.org/sitemap.xml.gz"}}
 request:=func(method,path,origin string,form url.Values)*httptest.ResponseRecorder{
 r:=httptest.NewRequest(method,path,strings.NewReader(form.Encode()))
 r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
 r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
 r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("Origin",origin)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 if w:=request("GET","/workspace/sitemaps?project="+own+"&property="+challenge,"",nil);w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/sitemap-refresh"){t.Fatal(w.Code)}
 for _,tc:=range []struct{name,role,origin,key,value string;verified bool}{
 {"seo","seo","https://id.example.org","","",true},
 {"unverified","owner","https://id.example.org","","",false},
 {"foreign property","owner","https://id.example.org","property",other,true},
 {"foreign project","owner","https://id.example.org","project",other,true},
 {"csrf","owner","https://id.example.org","csrf","wrong",true},
 {"cross-origin","owner","https://evil.example","","",true},
 }{t.Run(tc.name,func(t *testing.T){
 s.role,s.confirmed=tc.role,tc.verified
 form:=url.Values{};for k,vs:=range v{form[k]=append([]string(nil),vs...)}
 if tc.key!=""{form.Set(tc.key,tc.value)}
 w:=request("POST","/workspace/sitemap-refresh",tc.origin,form)
 if w.Code!=403||s.refreshes!=0{t.Fatal(w.Code,s.refreshes)}
 })}
 s.role,s.confirmed="owner",true
 w:=request("POST","/workspace/sitemap-refresh","https://id.example.org",v)
 if w.Code!=200||s.refreshes!=1||!strings.Contains(w.Body.String(),"Запрос на повторный обход Sitemap принят"){t.Fatal(w.Code,s.refreshes,w.Body.String())}
}
