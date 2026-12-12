package websearch
import("context";"net/http/httptest";"strings";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestProjectCounterOnlyOnHome(t *testing.T){
 h,e:=New(pagedStub(func(context.Context,string,int)(search.PageResult,error){return search.PageResult{},nil}));if e!=nil{t.Fatal(e)}
 c:=&ProjectCounter{};c.value.Store(&counterConfig{ID:"12345",Placement:"footer",Observed:time.Now()});h.SetProjectCounter(c)
 for _,v:=range []struct{path string;want bool}{{"/",true},{"/search?q=private",false},{"/privacy",false}}{
  w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","https://aionet.ru"+v.path,nil))
  if strings.Contains(w.Body.String(),"data-counter=\"12345\"")!=v.want||strings.Contains(w.Header().Get("Content-Security-Policy"),"https://mc.yandex.ru")!=v.want{t.Fatal(v,w.Code)}
 }
}
