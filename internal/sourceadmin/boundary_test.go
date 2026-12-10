package sourceadmin

import (
 "crypto/sha256"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestPrivateAdminBoundary(t *testing.T){
 password:=strings.Repeat("p",64)
 h:=&Admin{host:"127.0.0.1:8090",origin:"http://127.0.0.1:8090",password:sha256.Sum256([]byte(password)),slots:make(chan struct{},2)}
 for _,tc:=range []struct{peer,host,header,value string;auth bool;want int}{
  {"127.0.0.1:50000",h.host,"","",false,401},
  {"127.0.0.1:50000",h.host,"","",true,404},
  {"192.0.2.1:50000",h.host,"","",true,403},
  {"127.0.0.1:50000","evil.example","", "",true,403},
  {"127.0.0.1:50000",h.host,"X-Forwarded-For","192.0.2.1",true,403},
  {"127.0.0.1:50000",h.host,"Forwarded","for=192.0.2.1",true,403},
  {"127.0.0.1:50000",h.host,"Sec-Fetch-Site","cross-site",true,404},
  {"127.0.0.1:50000",h.host,"Authorization","Basic invalid",true,403},
 }{
  req:=httptest.NewRequest("GET","/unknown",nil);req.Host=tc.host;req.RemoteAddr=tc.peer
  if tc.auth{req.SetBasicAuth("operator",password)}
  if tc.header!=""{req.Header.Add(tc.header,tc.value)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if w.Code!=tc.want{t.Fatal(tc,w.Code)}
 }
}

func TestAdminStylesRequireLogin(t *testing.T){
 password:=strings.Repeat("p",64)
 h:=&Admin{host:"127.0.0.1:8090",origin:"http://127.0.0.1:8090",password:sha256.Sum256([]byte(password)),slots:make(chan struct{},2)}
 for _,auth:=range []bool{false,true}{
  req:=httptest.NewRequest("GET","/admin.css",nil);req.Host=h.host;req.RemoteAddr="127.0.0.1:50000"
  if auth{req.SetBasicAuth("operator",password)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if !auth&&w.Code!=401||auth&&(w.Code!=200||w.Header().Get("Content-Type")!="text/css; charset=utf-8"||!strings.Contains(w.Body.String(),"--blue")){t.Fatal(auth,w.Code)}
 }
}

func TestExplicitHTTPSProxyOrigin(t *testing.T){
 h:=&Admin{host:"127.0.0.1:8090",origin:"http://127.0.0.1:8090"}
 if e:=h.SetProxyOrigin("https://192.0.2.1:8443");e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{host,header string;want int}{
 {"192.0.2.1:8443","",401},{"127.0.0.1:8090","",401},{"evil.example","",403},{"192.0.2.1:8443","X-Forwarded-For",403},
 }{
 r:=httptest.NewRequest("GET","/",nil);r.Host=tc.host;r.RemoteAddr="127.0.0.1:12345";if tc.header!=""{r.Header.Set(tc.header,"x")}
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=tc.want{t.Fatal(tc,w.Code)}
 }
 for _,raw:=range []string{"http://192.0.2.1","https://192.0.2.1/path","https://user@192.0.2.1"}{if h.SetProxyOrigin(raw)==nil{t.Fatal("invalid origin",raw)}}
}

func TestBrowserImportBoundary(t *testing.T){
 password:=strings.Repeat("p",64)
 h:=&Admin{host:"127.0.0.1:8090",origin:"http://127.0.0.1:8090",csrf:"token",password:sha256.Sum256([]byte(password)),slots:make(chan struct{},2)}
 if e:=h.SetProxyOrigin("https://192.0.2.1:8443");e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{origin,token string;want int}{{"https://192.0.2.1:8443","token",400},{"null","token",403},{"https://evil.example","token",403},{"https://192.0.2.1:8443","old",403}}{
 r:=httptest.NewRequest("POST","/import",strings.NewReader("csrf="+tc.token));r.Host=h.proxyHost;r.RemoteAddr="127.0.0.1:12345";r.SetBasicAuth("operator",password);r.Header.Set("Origin",tc.origin);r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=tc.want||w.Header().Get("Referrer-Policy")!="same-origin"{t.Fatal(tc,w.Code)}
 }
}

func TestAdminCSRFStableAcrossRestart(t *testing.T){
 secret:=strings.Repeat("x",64);s:=&bulkStub{}
 a,e:=NewAdmin(s,"127.0.0.1:8090",secret);if e!=nil{t.Fatal(e)}
 b,e:=NewAdmin(s,"127.0.0.1:8090",secret);if e!=nil{t.Fatal(e)}
 rotated,e:=NewAdmin(s,"127.0.0.1:8090",strings.Repeat("y",64));if e!=nil{t.Fatal(e)}
 if a.csrf!=b.csrf||a.csrf==rotated.csrf||len(a.csrf)!=64{t.Fatal("unstable or unbound token")}
 if e=b.SetProxyOrigin("https://192.0.2.1:8443");e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{origin,body string;want int}{
 {b.proxyOrigin,"csrf="+a.csrf,204},{b.proxyOrigin,"csrf=old",403},{b.proxyOrigin,"",403},{b.proxyOrigin,"csrf=%GG",400},{"https://evil.example","csrf="+a.csrf,403},
 }{
 r:=httptest.NewRequest("POST","/check-form",strings.NewReader(tc.body));r.Host=b.proxyHost;r.RemoteAddr="127.0.0.1:12345";r.SetBasicAuth("operator",secret);r.Header.Set("Origin",tc.origin);r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 w:=httptest.NewRecorder();b.ServeHTTP(w,r);if w.Code!=tc.want{t.Fatal(tc,w.Code)}
 }
}
