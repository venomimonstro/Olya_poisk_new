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

type inspectStore struct{reportStore; inspections int}
func(s *inspectStore) InspectURL(_ context.Context,_ string,project,property,raw string)(webmaster.Inspection,error){
 s.inspections++
 if project!=own||property!=challenge||raw!="https://example.org/a?b=1&a=2"{return webmaster.Inspection{},webmaster.ErrProof}
 return webmaster.Inspection{URL:raw,Status:"published",Queue:"unknown"},nil
}
func TestInspectURLHTTP(t *testing.T){
 s:=&inspectStore{reportStore:reportStore{fakeStore:fakeStore{role:"seo"},confirmed:true}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 v:=url.Values{"csrf":{token},"project":{own},"property":{challenge},"url":{"https://example.org/a?b=1&a=2"}}
 request:=func(method,path,origin string,form url.Values)*httptest.ResponseRecorder{
 r:=httptest.NewRequest(method,path,strings.NewReader(form.Encode()))
 r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
 r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
 r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 r.Header.Set("Origin",origin)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w:=request("GET","/workspace?project="+own,"",nil)
 if w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/inspect"){t.Fatal(w.Code)}
 for _,tc:=range []struct{name,role,origin,key,value string;verified bool}{
 {"viewer","viewer","https://id.example.org","","",true},
 {"unverified","seo","https://id.example.org","","",false},
 {"foreign property","seo","https://id.example.org","property",other,true},
 {"foreign project","seo","https://id.example.org","project",other,true},
 {"csrf","seo","https://id.example.org","csrf","wrong",true},
 {"cross-origin","seo","https://evil.example","","",true},
 }{t.Run(tc.name,func(t *testing.T){
 s.role,s.confirmed=tc.role,tc.verified
 form:=url.Values{};for k,vs:=range v{form[k]=append([]string(nil),vs...)}
 if tc.key!=""{form.Set(tc.key,tc.value)}
 w:=request("POST","/workspace/inspect",tc.origin,form)
 if w.Code!=403||s.inspections!=0{t.Fatal(w.Code,s.inspections)}
 })}
 s.role,s.confirmed="seo",true
 w=request("POST","/workspace/inspect","https://id.example.org",v)
 if w.Code!=200||s.inspections!=1||!strings.Contains(w.Body.String(),"Разрешена публикация текущего указателя")||!strings.Contains(w.Body.String(),"b=1&amp;a=2"){t.Fatal(w.Code,s.inspections,w.Body.String())}
 if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("cache header")}
}
