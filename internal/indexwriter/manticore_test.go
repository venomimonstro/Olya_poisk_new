package indexwriter

import("context";"encoding/json";"net/http";"net/http/httptest";"strings";"testing")
func TestWriteVerified(t *testing.T){
 for _,wrong:=range []bool{false,true}{
  digest:=strings.Repeat("a",64);calls:=0
  server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   calls++;u,p,ok:=r.BasicAuth();if !ok||u!="writer"||p!="test-only"{t.Error("missing credentials")}
   var req map[string]any;if json.NewDecoder(r.Body).Decode(&req)!=nil||req["table"]!="oly_web"{t.Error("invalid request")}
   switch r.URL.Path{case "/replace":if doc,ok:=req["doc"].(map[string]any);!ok||doc["headings"]!="Заголовок"{t.Error("missing headings")};w.Write([]byte("{\"table\":\"oly_web\",\"id\":12,\"result\":\"created\"}"))
   case "/search":d:=digest;if wrong{d="wrong"};json.NewEncoder(w).Encode(map[string]any{"hits":map[string]any{"hits":[]any{map[string]any{"_id":12,"_source":map[string]any{"document_id":2,"revision_digest":d,"active_hint":1}}}}})
   default:t.Error(r.URL.Path);w.WriteHeader(404)}
  }))
  m,e:=NewManticore(server.URL,"writer","test-only");if e!=nil{server.Close();t.Fatal(e)}
  e=m.WriteVerified(context.Background(),Record{RevisionID:12,DocumentID:2,SiteID:3,Host:"example.org",URL:"https://example.org/",Body:"текст",Digest:digest,Headings:"Заголовок"})
  server.Close();if (e!=nil)!=wrong||calls!=2{t.Fatal(wrong,calls,e)}
 }
}
