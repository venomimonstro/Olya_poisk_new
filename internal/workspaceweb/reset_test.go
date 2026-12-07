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

type resetStore struct {
 fakeStore
 resets int
}

func (s *resetStore) Properties(context.Context,string,string)([]webmaster.Property,error){
 return []webmaster.Property{{ID:other,Origin:"https://example.org",Verified:s.resets==0}},nil
}
func (s *resetStore) ResetVerification(_ context.Context,_ string,project,property string)error{
 if project!=own||property!=other{return webmaster.ErrProof}
 s.resets++
 return nil
}

func TestResetVerificationHTTP(t *testing.T){
 s:=&resetStore{fakeStore:fakeStore{role:"owner"}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 request:=func(method,path,origin string,v url.Values)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,path,strings.NewReader(v.Encode()))
  r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
  r.AddCookie(&http.Cookie{Name:csrfName,Value:token})
  r.Header.Set("Content-Type","application/x-www-form-urlencoded")
  r.Header.Set("Origin",origin)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w:=request("GET","/workspace?project="+own,"",nil)
 if w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/reset-verification"){t.Fatal(w.Code,w.Body.String())}
 v:=url.Values{"csrf":{token},"project":{own},"property":{other},"confirm":{"yes"}}
 for _,tc:=range []struct{name,role,origin,key,value string;status int}{
  {"cross-origin","owner","https://evil.example","","",403},
  {"viewer","viewer","https://id.example.org","","",403},
  {"foreign project","owner","https://id.example.org","project",other,403},
  {"csrf","owner","https://id.example.org","csrf","wrong",403},
  {"no confirmation","owner","https://id.example.org","confirm","no",403},
  {"invalid property","owner","https://id.example.org","property","bad",403},
 }{t.Run(tc.name,func(t *testing.T){
  s.role=tc.role
  copyV:=url.Values{};for k,vs:=range v{copyV[k]=append([]string(nil),vs...)}
  if tc.key!=""{copyV.Set(tc.key,tc.value)}
  w:=request("POST","/workspace/reset-verification",tc.origin,copyV)
  if w.Code!=tc.status||s.resets!=0{t.Fatal(w.Code,s.resets)}
 })}
 s.role="owner"
 w=request("POST","/workspace/reset-verification","https://id.example.org",v)
 if w.Code!=303||s.resets!=1||w.Header().Get("Location")!="/workspace?project="+own{t.Fatal(w.Code,s.resets)}
}
