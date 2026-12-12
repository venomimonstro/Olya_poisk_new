package websearch
import("testing";"net/http/httptest";"strings")
func TestDisplayPathR30(t *testing.T){
 for raw,want:=range map[string]string{"https://example.org/":"","https://example.org/catalog/%D1%81%D1%82%D0%BE%D0%BB?token=secret#part":" › catalog › стол","https://example.org/a/b/c/d":" › a › b › c › …"}{if got:=displayPath(raw);got!=want{t.Fatalf("%q != %q",got,want)}}
 if siteInitial("www.example.org")!="E"{t.Fatal("initial")}
 if strings.Contains(displayPath("https://example.org/a?secret=123"),"secret"){t.Fatal("query leaked")}
 w:=httptest.NewRecorder();serveFavicon(w,httptest.NewRequest("GET","/favicon.svg",nil));if w.Code!=200||!strings.Contains(w.Body.String(),"<svg"){t.Fatal(w.Code)}
}
