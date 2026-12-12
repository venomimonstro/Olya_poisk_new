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

func TestUnifiedSearchDesign(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return nil,nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
 body:=w.Body.String()
 for _,v:=range []string{"class=\"hero-brand\"","class=\"search-icon\"","name=\"color-scheme\"","class=\"region-choice\""}{if !strings.Contains(body,v){t.Fatal(v)}}
 if strings.Contains(body,"<script")||strings.Contains(body,"https://fonts."){t.Fatal("remote asset or script")}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=авто",nil))
 body=w.Body.String()
 for _,v:=range []string{"class=\"vertical-tabs\"","aria-current=\"page\">Интернет","class=\"coverage-heading\""}{if !strings.Contains(body,v){t.Fatal(v)}}
 if !strings.Contains(css,"prefers-color-scheme:dark")||!strings.Contains(css,"prefers-reduced-motion:reduce"){t.Fatal("accessibility media rules missing")}
}

func TestLocalSiteIconsInWebResults(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return []search.Hit{{Host:"example.org",URL:"https://example.org/",Title:"Example"}},nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=example",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"class=\"site-icon\"")||strings.Contains(w.Body.String(),"<img"){t.Fatal(w.Code)}
}
