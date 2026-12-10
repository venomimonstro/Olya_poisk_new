package websearch
import("context";"net/http/httptest";"strings";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestCoverageAlwaysVisible(t *testing.T){
 h,e:=New(pagedStub(func(context.Context,string,int)(search.PageResult,error){return search.PageResult{},nil}));if e!=nil{t.Fatal(e)}
 c:=&IndexCoverage{};h.SetIndexCoverage(c)
 for _,ready:=range []bool{false,true}{
 if ready{c.value.Store(&CoverageSnapshot{Sites:103,Approved:100,Pages:1144,Observed:time.Now()})}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=ремонт",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"Индекс AIONET"){t.Fatal(w.Code,w.Body.String())}
 if ready&&!strings.Contains(w.Body.String(),">1144<"){t.Fatal("missing count")}
 }
}
