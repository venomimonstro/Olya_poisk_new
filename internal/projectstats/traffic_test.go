package projectstats
import("testing";"net/http";"net/http/httptest";"encoding/json";"strings")
func TestAggregateOnly(t *testing.T){
 c:=New("search");h:=c.Wrap(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(200)}))
 r:=httptest.NewRequest("GET","https://aionet.ru/search?q=private-secret",nil);r.Header.Set("Referer","https://google.com/?q=private-secret");r.Header.Set("User-Agent","mobile private-secret")
 h.ServeHTTP(httptest.NewRecorder(),r)
 w:=httptest.NewRecorder();r=httptest.NewRequest("GET","http://127.0.0.1:8080/internal/project-traffic",nil);r.RemoteAddr="127.0.0.1:4321";h.ServeHTTP(w,r)
 var rows []Row
 if w.Code!=200||strings.Contains(w.Body.String(),"private-secret")||json.Unmarshal(w.Body.Bytes(),&rows)!=nil||len(rows)!=1||rows[0].Views!=1||rows[0].Channel!="search"||rows[0].Device!="mobile"{t.Fatal(w.Code,w.Body.String())}
 w=httptest.NewRecorder();r=httptest.NewRequest("GET","https://aionet.ru/internal/project-traffic",nil);r.RemoteAddr="127.0.0.1:4321";h.ServeHTTP(w,r);if w.Code!=404{t.Fatal(w.Code)}
}
