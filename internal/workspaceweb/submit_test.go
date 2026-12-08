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

type submitStore struct{reportStore; submissions int}
func(s *submitStore) SubmitURL(_ context.Context,_ string,project,property,raw,kind string)(string,error){
 if project!=own||property!=challenge||raw!="https://example.org/sitemap.xml.gz"||kind!="sitemap"{return "",webmaster.ErrProof}
 s.submissions++;return "queued",nil
}
func TestSubmissionHTTP(t *testing.T){
 s:=&submitStore{reportStore:reportStore{fakeStore:fakeStore{role:"owner"},confirmed:true}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 v:=url.Values{"csrf":{token},"project":{own},"property":{challenge},"url":{"https://example.org/sitemap.xml.gz"},"kind":{"sitemap"}}
 request:=func(method,path,origin string,form url.Values)*httptest.ResponseRecorder{
 r:=httptest.NewRequest(method,path,strings.NewReader(form.Encode()))
 r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
 r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
 r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 r.Header.Set("Origin",origin)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 if w:=request("GET","/workspace?project="+own,"",nil);w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/submit"){t.Fatal(w.Code)}
 for _,tc:=range []struct{name,role,origin,key,value string;verified bool}{
 {"seo","seo","https://id.example.org","","",true},
 {"unverified","owner","https://id.example.org","","",false},
 {"foreign property","owner","https://id.example.org","property",other,true},
 {"foreign project","owner","https://id.example.org","project",other,true},
 {"csrf","owner","https://id.example.org","csrf","wrong",true},
 {"cross-origin","owner","https://evil.example","","",true},
 {"kind","owner","https://id.example.org","kind","unknown",true},
 }{t.Run(tc.name,func(t *testing.T){
 s.role,s.confirmed=tc.role,tc.verified
 form:=url.Values{};for k,vs:=range v{form[k]=append([]string(nil),vs...)}
 if tc.key!=""{form.Set(tc.key,tc.value)}
 w:=request("POST","/workspace/submit",tc.origin,form)
 if w.Code!=403||s.submissions!=0{t.Fatal(w.Code,s.submissions)}
 })}
 s.role,s.confirmed="owner",true
 w:=request("POST","/workspace/submit","https://id.example.org",v)
 if w.Code!=200||s.submissions!=1||!strings.Contains(w.Body.String(),"Задание добавлено в очередь"){t.Fatal(w.Code,s.submissions)}
}
