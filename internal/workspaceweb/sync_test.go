package workspaceweb

import("context";"net/http";"net/http/httptest";"net/url";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/webmaster")
type syncFake struct{calls int;protocol,scope,action string;result webmaster.SyncResult}
func(s *syncFake)ReceiveSync(_ context.Context,scope,protocol,key,event,action string,urls []string)(webmaster.SyncResult,error){
 s.calls++;s.protocol=protocol;s.scope=scope;s.action=action;return s.result,nil
}
func TestSyncRoutes(t *testing.T){
 s:=&syncFake{result:webmaster.SyncResult{Status:"ok",Scheduled:1}}
 fallback:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)})
 h:=WrapSync(fallback,s,true)
 native:=`{"origin":"https://example.org","event_id":"12345678-1234-4234-8234-123456789abc","action":"delete","urls":["https://example.org/news"]}`
 req:=func(h http.Handler,method,path,body,auth string,cookie bool)int{
  r:=httptest.NewRequest(method,path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");if auth!=""{r.Header.Set("Authorization",auth)};if cookie{r.AddCookie(&http.Cookie{Name:"session",Value:"x"})}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w.Code
 }
 token:="Bearer "+strings.Repeat("a",64)
 if c:=req(WrapSync(fallback,s,false),"POST","/sync/v1/events",native,token,false);c!=404||s.calls!=0{t.Fatal(c,s.calls)}
 if c:=req(h,"POST","/sync/v1/events",native,"",false);c!=403||s.calls!=0{t.Fatal(c,s.calls)}
 if c:=req(h,"POST","/sync/v1/events",native,token,true);c!=400||s.calls!=0{t.Fatal(c,s.calls)}
 if c:=req(h,"POST","/sync/v1/events",native,token,false);c!=200||s.calls!=1||s.action!="delete"||s.protocol!="native"{t.Fatal(c,s)}
 if c:=req(h,"POST","/sync/v1/events",native+"{}",token,false);c!=400||s.calls!=1{t.Fatal(c,s.calls)}
 if c:=req(h,"POST","/sync/v1/events",strings.Replace(native,`"action":"delete"`,`"action":"delete","Action":"update"`,1),token,false);c!=400||s.calls!=1{t.Fatal(c,s.calls)}
 if c:=req(h,"POST","/indexnow",`{"host":"example.org","key":"abcdefgh","keyLocation":"http://127.0.0.1/key.txt","urlList":["https://example.org/a"]}`,"",false);c!=422||s.calls!=1{t.Fatal(c,s.calls)}
 path:="/indexnow?"+url.Values{"url":{"https://example.org/a"},"key":{"abcdefgh"}}.Encode()
 if c:=req(h,"GET",path,"","",false);c!=200||s.calls!=2||s.protocol!="indexnow"||s.scope!="https://example.org"{t.Fatal(c,s)}
 s.result.Status="quota";if c:=req(h,"GET",path,"","",false);c!=429{t.Fatal(c)}
 if c:=req(h,"GET","/workspace","","",false);c!=204{t.Fatal(c)}
}
