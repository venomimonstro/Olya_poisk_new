package websearch
import("context";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
type stub func(context.Context,string)([]search.Hit,error)
func(s stub)Search(c context.Context,q string)([]search.Hit,error){return s(c,q)}
func TestRenderEscapes(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return []search.Hit{{URL:"https://example.com/",Title:"<script>alert(1)</script>",Host:"example.com",Snippet:"<img src=x>"}},nil}))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=test",nil));body:=w.Body.String()
 if w.Code!=200||strings.Contains(body,"<script>")||strings.Contains(body,"<img")||!strings.Contains(body,"&lt;script&gt;")||w.Header().Get("Cache-Control")!="no-store"{t.Fatal(w.Code,body)}
}
func TestStates(t *testing.T){
 for _,tc:=range []struct{path string;err error;status int}{{"/search?q=test",search.ErrBusy,429},{"/search?q=test",search.ErrUnavailable,503},{"/search?q=test",nil,200},{"/search?q=a&q=b",nil,400},{"/search?q=OR",nil,400},{"/unknown",nil,404},{"/",nil,200}}{
  h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return nil,tc.err}));w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",tc.path,nil));if w.Code!=tc.status{t.Fatal(tc,w.Code)}
 }
}
