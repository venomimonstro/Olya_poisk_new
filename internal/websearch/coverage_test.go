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

func TestCoverageDiscoveryNotInflated(t *testing.T){
 c:=&IndexCoverage{};c.value.Store(&CoverageSnapshot{Sites:36138,Approved:36101,Pages:52936,Observed:time.Now(),Discovery:&DiscoveryProgress{Candidates:1007200,PublishedSites:18940,Observed:time.Now()}})
 got:=c.Get();if got.Sites!=36138||got.Discovery==nil||got.Discovery.Candidates!=1007200{t.Fatal(got)}
 c.value.Store(&CoverageSnapshot{Observed:time.Now().Add(-20*time.Minute),Discovery:&DiscoveryProgress{Observed:time.Now().Add(-20*time.Minute)}})
 if v:=c.Get();!v.Stale||v.Discovery==nil||!v.Discovery.Stale{t.Fatal(v)}
}

func TestR34HomeDiscoveryCoverage(t *testing.T){
 h,e:=New(pagedStub(func(context.Context,string,int)(search.PageResult,error){return search.PageResult{},nil}));if e!=nil{t.Fatal(e)}
 c:=&IndexCoverage{};h.SetIndexCoverage(c)
 c.value.Store(&CoverageSnapshot{Sites:36394,Approved:36357,Pages:60238,Observed:time.Now(),Discovery:&DiscoveryProgress{Candidates:1007200,PublishedSites:18000,Observed:time.Now().Add(-time.Hour)}})
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
 for _,want:=range []string{"1\u202f007\u202f200","36\u202f394","60\u202f238","Доменов в базе обнаружения","устарел"}{if !strings.Contains(w.Body.String(),want){t.Fatal(want,w.Code)}}
}
