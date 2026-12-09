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
  {"127.0.0.1:50000",h.host,"Sec-Fetch-Site","cross-site",true,403},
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
