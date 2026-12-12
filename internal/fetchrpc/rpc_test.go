package fetchrpc
import("context";"net";"net/http";"net/http/httptest";"path/filepath";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/fetch")
func TestPrivateRPC(t *testing.T){
 token:=strings.Repeat("x",43)
 h:=&handler{token,func(_ context.Context,q request)(fetch.Result,error){return fetch.Result{URL:q.URL,Status:200,Header:http.Header{"Content-Type":{"text/html"},"Set-Cookie":{"secret=x"}},Body:[]byte("<body>ok</body>")},nil},make(chan struct{},1)}
 sock:=filepath.Join(t.TempDir(),"f.sock")
 l,e:=net.Listen("unix",sock);if e!=nil{t.Fatal(e)}
 s:=&http.Server{Handler:h};done:=make(chan error,1);go func(){done<-s.Serve(l)}();defer func(){s.Close();<-done}()
 c,e:=NewRemote(sock,token);if e!=nil{t.Fatal(e)}
 got,e:=c.Fetch(context.Background(),"https://example.org/",fetch.Page)
 if e!=nil||string(got.Body)!="<body>ok</body>"||got.Header.Get("Set-Cookie")!=""{t.Fatal(got,e)}
 bad,_:=NewRemote(sock,strings.Repeat("y",43));if _,e=bad.Fetch(context.Background(),"https://example.org/",fetch.Page);e==nil{t.Fatal("bad token accepted")}
 if _,e=c.Fetch(context.Background(),"https://example.org/private",fetch.Robots);e==nil{t.Fatal("bad robots path")}
}
func TestRPCRejectMalformed(t *testing.T){
 h:=&handler{strings.Repeat("x",43),func(context.Context,request)(fetch.Result,error){t.Fatal("network execution");return fetch.Result{},nil},make(chan struct{},1)}
 for _,body:=range []string{"{}",`{"URL":"https://example.org/","Kind":0,"unknown":true}`,`{"URL":"https://example.org/","url":"https://example.org/","Kind":0}`,`{"URL":"https://example.org/","Kind":0,"kind":0}`,strings.Repeat("x",maxRequest+1)}{
  r:=httptest.NewRequest("POST","/v1/fetch",strings.NewReader(body));r.Host="oly-fetch";r.Header.Set("Authorization","Bearer "+h.token);r.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=400{t.Fatal(w.Code)}
 }
}

func TestProductionHandlerRejectsPrivateIP(t *testing.T){
 token:=strings.Repeat("x",43)
 h,e:=NewHandler(token,nil,1);if e!=nil{t.Fatal(e)}
 r:=httptest.NewRequest("POST","/v1/fetch",strings.NewReader(`{"URL":"http://127.0.0.1/","Kind":0}`))
 r.Host="oly-fetch";r.Header.Set("Authorization","Bearer "+token);r.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=502{t.Fatal(w.Code)}
}

func TestRPCRejectAmbiguousHeaders(t *testing.T){
 token:=strings.Repeat("x",43)
 h:=&handler{token,func(context.Context,request)(fetch.Result,error){t.Fatal("network execution");return fetch.Result{},nil},make(chan struct{},1)}
 for _,tc:=range []struct{host,path string;auth,media []string;encoding string;want int}{
  {"evil.example","/v1/fetch",[]string{"Bearer "+token},[]string{"application/json"},"",404},
  {"oly-fetch","/v1/fetch?",[]string{"Bearer "+token},[]string{"application/json"},"",404},
  {"oly-fetch","/v1/fetch",[]string{"Bearer "+token,"Bearer wrong"},[]string{"application/json"},"",401},
  {"oly-fetch","/v1/fetch",[]string{"Bearer "+token},[]string{"application/json","text/plain"},"",415},
  {"oly-fetch","/v1/fetch",[]string{"Bearer "+token},[]string{"application/json"},"gzip",415},
 }{
  req:=httptest.NewRequest("POST",tc.path,strings.NewReader("{}"));req.Host=tc.host
  for _,v:=range tc.auth{req.Header.Add("Authorization",v)}
  for _,v:=range tc.media{req.Header.Add("Content-Type",v)}
  if tc.encoding!=""{req.Header.Set("Content-Encoding",tc.encoding)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=tc.want{t.Fatal(tc,w.Code)}
 }
}

func TestRemoteConnectionCapacity(t *testing.T){
 r,e:=NewRemote("/tmp/oly-test.sock",strings.Repeat("x",43));if e!=nil{t.Fatal(e)}
 tr,ok:=r.http.Transport.(*http.Transport)
 if !ok||tr.MaxConnsPerHost!=24||tr.MaxIdleConnsPerHost!=24||tr.MaxIdleConns!=24{t.Fatal("remote transport must accommodate 24 isolated fetch slots")}
}
