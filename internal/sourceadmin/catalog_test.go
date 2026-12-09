package sourceadmin
import("testing";"strings";"errors";"net/http")
func TestCatalogParser(t *testing.T){
 b:=[]byte("1\thttps://example.com/\tTitle\n2\texample.org\tAnother\n3\thttps://example.com/\tDuplicate\n4\thttps://yandex.ru/\tExcluded\n5\thttp://127.0.0.1/\tLocal\n")
 got,e:=parseCatalog(b);if e!=nil||strings.Join(got,",")!="https://example.com,https://example.org"{t.Fatal(got,e)}
 if _,e=parseCatalog([]byte("<html>error</html>"));e==nil{t.Fatal("HTML accepted")}
}
func TestCatalogJob(t *testing.T){
 dir:=t.TempDir()
 if e:=startCatalog(dir,catalogURL,1000);e!=nil{t.Fatal(e)}
 j,e:=loadCatalog(dir);if e!=nil||j.Page!=1||j.Limit!=1000||j.State!="queued"{t.Fatal(j,e)}
 if !errors.Is(startCatalog(dir,catalogURL,100),errCatalogQueued){t.Fatal("duplicate job")}
 for _,s:=range []string{"https://example.com/","https://www.liveinternet.ru/rating/ru/?x=1","http://www.liveinternet.ru/rating/ru/"}{if validCatalogURL(s){t.Fatal(s)}}
}

func TestCatalogCategoryURL(t *testing.T){
 raw:="https://www.liveinternet.ru/rating/ru/#period=month;geo=ru;group=auto;"
 j,e:=parseCatalogURL(raw);if e!=nil||catalogTarget(j)!="https://www.liveinternet.ru/rating/ru/auto/month.tsv?page=1"{t.Fatal(j,e)}
 dir:=t.TempDir();if e=startCatalog(dir,raw,100);e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||j.Group!="auto"||j.Period!="month"||j.RatingURL!=raw{t.Fatal(j,e)}
 j.Page=2;if e=saveCatalog(dir,j);e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||catalogTarget(j)!="https://www.liveinternet.ru/rating/ru/auto/month.tsv?page=2"{t.Fatal(j,e)}
 for _,f:=range []string{"group=../auto","group=auto;group=other","geo=us","period=bad","page=0","group=auto%2Ffoo","unknown=x"}{if validCatalogURL("https://www.liveinternet.ru/rating/ru/#"+f){t.Fatal(f)}}
}

func TestCatalogRedirect(t *testing.T){
 first,_:=http.NewRequest("GET","https://www.liveinternet.ru/robots.txt",nil)
 for _,tc:=range []struct{url string;ok bool}{
 {"https://liveinternet.ru/robots.txt",true},{"http://liveinternet.ru/robots.txt",false},{"https://example.com/robots.txt",false},{"https://www.liveinternet.ru/",false},
 }{r,_:=http.NewRequest("GET",tc.url,nil);if (catalogRedirect(r,[]*http.Request{first})==nil)!=tc.ok{t.Fatal(tc)}}
}
