package websearch
import("context";"net/http/httptest";"strings";"testing";"net/url";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestRegionSelection(t *testing.T){
 h,_:=New(pagedStub(func(context.Context,string,int)(search.PageResult,error){var hits []search.Hit;for i:=0;i<10;i++{hits=append(hits,search.Hit{Title:"Ремонт",URL:"https://example.org/"})};return search.PageResult{SearchResult:search.SearchResult{Hits:hits},HasNext:true},nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=ремонт&region="+url.QueryEscape("Москва"),nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"region="+url.QueryEscape("Москва"))||!strings.Contains(w.Body.String(),"selected"){t.Fatal(w.Code,w.Body.String())}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=ремонт&region=bad",nil));if w.Code!=400{t.Fatal(w.Code)}
}
