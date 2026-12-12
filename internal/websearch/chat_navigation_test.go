package websearch
import("context";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestCanonicalChatNavigation(t *testing.T){
 h,e:=New(stub(func(context.Context,string)([]search.Hit,error){return nil,nil}));if e!=nil{t.Fatal(e)}
 const origin="https://45.144.177.99"
 if e=h.Configure(Options{Parallel:2,ChatOrigin:origin});e!=nil{t.Fatal(e)}
 for _,path:=range []string{"/","/search?q=BMW"}{
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",path,nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),`formaction="https://45.144.177.99/ai"`)||!strings.Contains(w.Body.String(),`href="https://45.144.177.99/ai"`)||!strings.Contains(w.Header().Get("Content-Security-Policy"),"form-action 'self' "+origin){t.Fatal(path,w.Code)}
 }
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/ai?q=BMW&next=https://evil.example",nil))
 if w.Code!=303||w.Header().Get("Location")!=origin+"/ai?q=BMW"{t.Fatal(w.Code,w.Header())}
 for _,s:=range []string{"http://45.144.177.99","https://45.144.177.99:8443","https://127.0.0.1","https://45.144.177.99/path"}{if validChatOrigin(s){t.Fatal(s)}}
}
