package websearch
import("context";"net/http/httptest";"strings";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestFeedbackPing(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return []search.Hit{{Title:"Example",Host:"example.org",URL:"https://example.org/"}},nil}))
 f:=search.NewFeedback(false);h.SetFeedback(f)
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=example",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),`href="https://example.org/"`)||!strings.Contains(w.Body.String(),`ping="/search?feedback=`){t.Fatal(w.Code)}
 token:=f.Issue("example.org",1,time.Now())
 for i:=0;i<2;i++{r:=httptest.NewRequest("POST","/search?feedback="+token,strings.NewReader("PING"));r.Header.Set("Content-Type","text/ping");r.Header.Set("Sec-Fetch-Site","same-origin");w=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatal(w.Code)}}
 if f.Snapshot(time.Now())["observed_clicks"]!=uint64(1){t.Fatal("duplicate")}
}
