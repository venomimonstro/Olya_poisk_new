package identity

import(
 "context"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"
)
type fakeAuth struct{requests,verifies,logouts int}
func(a *fakeAuth)Request(context.Context,string,Mailer)(string,error){a.requests++;return strings.Repeat("a",32),nil}
func(a *fakeAuth)Verify(context.Context,string,string)(Session,error){a.verifies++;token,_,e:=NewSession();return Session{"account",token},e}
func(a *fakeAuth)Authenticate(context.Context,string)(string,error){return "account",nil}
func(a *fakeAuth)Logout(context.Context,string)error{a.logouts++;return nil}
type fakeMail struct{}
func(fakeMail)SendCode(context.Context,string,string)error{return nil}

func TestLoginHTTP(t *testing.T){
 a:=&fakeAuth{};h,e:=NewHandler(a,fakeMail{},"https://id.example.org",2);if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
 cookies:=w.Result().Cookies();if w.Code!=200||len(cookies)!=1||!cookies[0].Secure||!cookies[0].HttpOnly||cookies[0].SameSite!=http.SameSiteStrictMode{t.Fatal(w.Code,cookies)}
 token:=cookies[0].Value
 post:=func(path,origin string,v url.Values,c *http.Cookie)*httptest.ResponseRecorder{
  r:=httptest.NewRequest("POST",path,strings.NewReader(v.Encode()))
  r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("Origin",origin);r.AddCookie(c)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 v:=url.Values{"csrf":{token},"email":{"a@mail.ru"}}
 if w=post("/auth/request","https://evil.example",v,cookies[0]);w.Code!=403||a.requests!=0{t.Fatal("cross origin request")}
 v.Set("csrf","wrong")
 if w=post("/auth/request","https://id.example.org",v,cookies[0]);w.Code!=403||a.requests!=0{t.Fatal("CSRF accepted")}
 v.Set("csrf",token)
 if w=post("/auth/request","https://id.example.org",v,cookies[0]);w.Code!=200||a.requests!=1||!strings.Contains(w.Body.String(),strings.Repeat("a",32)){t.Fatal(w.Code)}
 v=url.Values{"csrf":{token},"challenge":{strings.Repeat("a",32)},"code":{"12345678"}}
 w=post("/auth/verify","https://id.example.org",v,cookies[0])
 if w.Code!=200||a.verifies!=1{t.Fatal(w.Code)}
 foundSession,rotated:=false,false
 for _,c:=range w.Result().Cookies(){if c.Name==sessionCookie{foundSession=c.Secure&&c.HttpOnly&&c.Path=="/"&&c.Domain==""};if c.Name==csrfCookie{rotated=c.Value!=token}}
 if !foundSession||!rotated{t.Fatal("session or CSRF missing")}
}
func TestSMTPConfig(t *testing.T){
 if _,e:=NewSMTP("smtp.example.org","user","secret","sender@example.org");e!=nil{t.Fatal(e)}
 for _,host:=range []string{"127.0.0.1","https://smtp.example.org","smtp.example.org:25","x\r\n.example.org"}{if _,e:=NewSMTP(host,"user","secret","sender@example.org");e==nil{t.Fatal(host)}}
 if _,e:=NewSMTP("smtp.example.org","user","secret","sender@example.org\r\nBcc: other@example.org");e==nil{t.Fatal("header injection")}
}

func TestHomeResumesExistingSession(t *testing.T){
 a:=&fakeAuth{}
 h,e:=NewHandler(a,fakeMail{},"https://id.example.org",2);if e!=nil{t.Fatal(e)}
 token,_,e:=NewSession();if e!=nil{t.Fatal(e)}
 r:=httptest.NewRequest("GET","/",nil);r.AddCookie(&http.Cookie{Name:sessionCookie,Value:token})
 w:=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=200||!strings.Contains(w.Body.String(),"Ваша сессия активна.")||strings.Contains(w.Body.String(),"/auth/request"){t.Fatal(w.Code,w.Body.String())}
 r=httptest.NewRequest("GET","/",nil);r.AddCookie(&http.Cookie{Name:sessionCookie,Value:"invalid"})
 w=httptest.NewRecorder();h.ServeHTTP(w,r)
 cleared:=false;for _,c:=range w.Result().Cookies(){if c.Name==sessionCookie&&c.MaxAge<0{cleared=true}}
 if w.Code!=200||!cleared{t.Fatal("stale cookie was not removed",w.Code)}
}

func TestPublicLoginR30(t *testing.T){
 a:=&fakeAuth{};h,e:=NewHandler(a,fakeMail{},"https://aionet.ru",2);if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/account",nil))
 // fakeAuth lacks the optional security adapter; public login still works.
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/login",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"Вход и регистрация"){t.Fatal(w.Code)}
 c:=w.Result().Cookies()[0];v:=url.Values{"csrf":{c.Value},"email":{"user@yandex.ru"}}
 r:=httptest.NewRequest("POST","/auth/request",strings.NewReader(v.Encode()));r.AddCookie(c);r.Header.Set("Origin","https://aionet.ru");r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 w=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200||a.requests!=1||!strings.Contains(w.Body.String(),"/login"){t.Fatal(w.Code)}
}
