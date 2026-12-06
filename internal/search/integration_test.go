package search
import("context";"encoding/json";"net/http";"net/http/httptest";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/publication")
func TestSearchIndexContract(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  u,p,ok:=r.BasicAuth();if !ok||u!="reader"||p!="local-test"||r.URL.Path!="/search"{t.Error("request contract")}
  var req map[string]any;if json.NewDecoder(r.Body).Decode(&req)!=nil||req["table"]!="oly_web"{t.Error("query contract")}
  w.Write([]byte(`{"hits":{"hits":[{"_id":10,"_source":{"document_id":1,"site_id":2,"host":"example.com","url":"https://example.com/a","title":"ремонт"}},{"_id":9,"_source":{"document_id":1,"site_id":2,"host":"example.com","url":"https://example.com/a","title":"old"}}]}}`))
 }));defer server.Close()
 backend,e:=NewManticore(server.URL,"reader","local-test");if e!=nil{t.Fatal(e)}
 registry,_:=publication.New(100);if e=registry.Replace(1,map[int64]int64{1:10},time.Now());e!=nil{t.Fatal(e)}
 engine,_:=New(backend,registry,2);hits,e:=engine.Search(context.Background(),"ремонт site:example.com");if e!=nil||len(hits)!=1||hits[0].RevisionID!=10{t.Fatal(hits,e)}
 if e=registry.Apply(publication.Event{Version:2,DocumentID:1});e!=nil{t.Fatal(e)}
 hits,e=engine.Search(context.Background(),"ремонт");if e!=nil||len(hits)!=0{t.Fatal(hits,e)}
}
