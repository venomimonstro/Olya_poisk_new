package sourceadmin
import("bytes";"mime/multipart";"net/http/httptest";"strings";"testing";"crypto/sha256")
func TestCatalogHTMLPreview(t *testing.T){
 secret:=strings.Repeat("x",64);h:=&Admin{host:"127.0.0.1:8090",origin:"http://127.0.0.1:8090",csrf:"token",password:sha256.Sum256([]byte(secret)),slots:make(chan struct{},2)}
 for _,token:=range []string{"token","wrong"}{
  var body bytes.Buffer;form:=multipart.NewWriter(&body);_ = form.WriteField("csrf",token)
  for _,domain:=range []string{"example.org","example.net"}{part,e:=form.CreateFormFile("html","rating.html");if e!=nil{t.Fatal(e)};_,_=part.Write([]byte("<a href='/stat/"+domain+"/'>Статистика сайта</a><a href='https://footer.example.com/'>Footer</a>"))}
  _=form.Close()
  req:=httptest.NewRequest("POST","/catalog-html",&body);req.Host=h.host;req.RemoteAddr="127.0.0.1:50000";req.SetBasicAuth("operator",secret);req.Header.Set("Origin",h.origin);req.Header.Set("Content-Type",form.FormDataContentType())
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if token=="wrong"{if w.Code!=403{t.Fatal(w.Code)};continue}
  if w.Code!=200||!strings.Contains(w.Body.String(),"https://example.org")||!strings.Contains(w.Body.String(),"https://example.net")||strings.Contains(w.Body.String(),"footer.example.com"){t.Fatal(w.Code,w.Body.String())}
 }
}
