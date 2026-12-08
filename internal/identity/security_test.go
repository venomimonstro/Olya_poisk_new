package identity

import("context";"net/http";"net/http/httptest";"net/url";"strings";"testing")
type securityFake struct{fakeAuth;revokes int}
func(s *securityFake)SecurityOverview(context.Context,string)(SecurityView,error){return SecurityView{Email:"a@mail.ru"},nil}
func(s *securityFake)RevokeSessions(context.Context,string,string)(bool,error){s.revokes++;return false,nil}
func TestSecurityHTTP(t *testing.T){
 a:=&securityFake{};h,e:=NewHandler(a,fakeMail{},"https://id.example.org",2);if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/",nil));c:=w.Result().Cookies()[0]
 token,_,_:=NewSession();v:=url.Values{"csrf":{c.Value},"target":{"others"}}
 for _,origin:=range []string{"https://evil.example","https://id.example.org"}{
  r:=httptest.NewRequest("POST","/auth/revoke-session",strings.NewReader(v.Encode()));r.Header.Set("Origin",origin);r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.AddCookie(c);r.AddCookie(&http.Cookie{Name:sessionCookie,Value:token})
  w=httptest.NewRecorder();h.ServeHTTP(w,r);if origin=="https://evil.example"&&(w.Code!=403||a.revokes!=0)||origin=="https://id.example.org"&&(w.Code!=303||a.revokes!=1){t.Fatal(w.Code,a.revokes)}
 }
}
