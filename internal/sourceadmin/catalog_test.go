package sourceadmin
import("testing";"strings")
func TestCatalogParser(t *testing.T){
 b:=[]byte("1\thttps://example.com/\tTitle\n2\texample.org\tAnother\n3\thttps://example.com/\tDuplicate\n4\thttps://yandex.ru/\tExcluded\n5\thttp://127.0.0.1/\tLocal\n")
 got,e:=parseCatalog(b);if e!=nil||strings.Join(got,",")!="https://example.com,https://example.org"{t.Fatal(got,e)}
 if _,e=parseCatalog([]byte("<html>error</html>"));e==nil{t.Fatal("HTML accepted")}
}
func TestCatalogJob(t *testing.T){
 dir:=t.TempDir()
 if e:=startCatalog(dir,catalogURL,1000);e!=nil{t.Fatal(e)}
 j,e:=loadCatalog(dir);if e!=nil||j.Page!=1||j.Limit!=1000||j.State!="queued"{t.Fatal(j,e)}
 if startCatalog(dir,catalogURL,100)==nil{t.Fatal("duplicate job")}
 for _,s:=range []string{"https://example.com/","https://www.liveinternet.ru/rating/ru/?x=1","http://www.liveinternet.ru/rating/ru/"}{if validCatalogURL(s){t.Fatal(s)}}
}
