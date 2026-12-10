package websearch

import("context";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestNumberedNavigation(t *testing.T){
 h,_:=New(pagedStub(func(context.Context,string,int)(search.PageResult,error){
  hits:=make([]search.Hit,10);for i:=range hits{hits[i]=search.Hit{Title:"ремонт",URL:"https://example.org/",Host:"example.org"}}
  return search.PageResult{SearchResult:search.SearchResult{Hits:hits},HasNext:true,AvailablePages:10},nil
 }))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=ремонт&page=3&region=Москва",nil))
 s:=w.Body.String()
 if w.Code!=200||!strings.Contains(s,"aria-label=\"Страница 10\"")||!strings.Contains(s,"class=\"page-current\" aria-current=\"page\" aria-label=\"Страница 3\""){t.Fatal(w.Code,s)}
 if !strings.Contains(s,"region=%D0%9C%D0%BE%D1%81%D0%BA%D0%B2%D0%B0"){t.Fatal("region missing")}
 if len(pageLinks("x","",true,1,1))!=0||len(pageLinks("x","",true,1,11))!=0{t.Fatal("invalid links")}
 if got:=pageLinks("x","Москва",true,1,3);!strings.Contains(got[2].URL,"type=products"){t.Fatal(got)}
}
