package websearch
import("context";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestSERPVersionedSidebar(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return nil,nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=авто",nil))
 s:=w.Body.String()
 if w.Code!=200||!strings.Contains(s,"</div><aside class=\"index-coverage\"")||!strings.Contains(s,"/assets/search.css?v="+cssVersion){t.Fatal(w.Code,s)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/assets/search.css?v="+cssVersion,nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),".serp-layout{display:grid"){t.Fatal(w.Code)}
}
