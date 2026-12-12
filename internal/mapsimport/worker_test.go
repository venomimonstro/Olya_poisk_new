package mapsimport
import("context";"io";"net/http";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/maps")
type transport func(*http.Request)(*http.Response,error)
func(f transport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestAPIPlanNestedRubrics(t *testing.T){
 c,_:=maps.FindCity("moscow")
 a:=API{Key:"test-key-000",Client:&http.Client{Transport:transport(func(r *http.Request)(*http.Response,error){
  raw:=`{"meta":{"code":200},"result":{"items":[{"id":"32","name":"Москва"}],"total":1}}`
  if strings.Contains(r.URL.Path,"rubric"){raw=`{"meta":{"code":200},"result":{"items":[{"id":"4","type":"general_rubric","rubrics":[{"id":"4503719886454906","type":"rubric"}]}],"total":1}}`;if r.URL.Query().Get("fields")!="items.rubrics"{t.Fatal("missing nested rubrics")}}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(raw)),Header:make(http.Header)},nil
 })}}
 region,ids,e:=a.Plan(context.Background(),c,"");if e!=nil||region!="32"||len(ids)!=1||ids[0]!="4503719886454906"{t.Fatal(region,ids,e)}
}
func TestAPIRateLimit(t *testing.T){
 a:=API{Key:"test-key-000",Client:&http.Client{Transport:transport(func(r *http.Request)(*http.Response,error){return &http.Response{StatusCode:429,Body:io.NopCloser(strings.NewReader("")),Header:make(http.Header)},nil})}}
 if _,_,e:=a.Page(context.Background(),"32","161",1);e==nil||!strings.Contains(e.Error(),"429"){t.Fatal(e)}
}
