package sourceadmin
import("testing";"strings";"errors";"net/http")
func TestCatalogParser(t *testing.T){
 b:=[]byte(`<!doctype html><html><body>
 <a href="/rating/ru/auto/index.html?page=2">2</a>
 <a href="/stat/example.com/">Статистика сайта</a>
 <a href="https://www.liveinternet.ru/stat/example.org/index.html">Статистика сайта</a>
 <a href="/stat/example.com/">Duplicate</a>
 <a href="/stat/ru/auto/">Category</a>
 <a href="/stat/yandex.ru/">Excluded</a>
 <a href="/stat/127.0.0.1/">Local</a>
 <a href="https://footer.example.net/">Footer</a>
 </body></html>`)
 got,e:=parseCatalog(b);if e!=nil||strings.Join(got,",")!="https://example.com,https://example.org"{t.Fatal(got,e)}
 if _,e=parseCatalog([]byte("<html><body><a href='https://example.com/'>Footer</a></body></html>"));e==nil{t.Fatal("empty shell accepted")}
}
func TestCatalogSnapshot(t *testing.T){
 got,e:=parseCatalogSnapshot("/stat/example.com/\nhttps://www.liveinternet.ru/stat/example.org/\nhttps://example.com/\nhttps://yandex.ru/")
 if e!=nil||strings.Join(got,",")!="https://example.com,https://example.org"{t.Fatal(got,e)}
 if _,e=parseCatalogSnapshot("https://www.liveinternet.ru/rating/ru/");e==nil{t.Fatal("empty snapshot accepted")}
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
 j,e:=parseCatalogURL(raw);if e!=nil||catalogTarget(j)!="https://www.liveinternet.ru/rating/ru/auto/month.html"{t.Fatal(j,e)}
 dir:=t.TempDir();if e=startCatalog(dir,raw,100);e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||j.Group!="auto"||j.Period!="month"||j.RatingURL!=raw{t.Fatal(j,e)}
 j.Page=2;if e=saveCatalog(dir,j);e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||catalogTarget(j)!="https://www.liveinternet.ru/rating/ru/auto/month.html?page=2"{t.Fatal(j,e)}
 for _,f:=range []string{"group=../auto","group=auto;group=other","geo=us","period=bad","page=0","group=auto%2Ffoo","unknown=x"}{if validCatalogURL("https://www.liveinternet.ru/rating/ru/#"+f){t.Fatal(f)}}
}

func TestCatalogRedirect(t *testing.T){
 first,_:=http.NewRequest("GET","https://www.liveinternet.ru/robots.txt",nil)
 for _,tc:=range []struct{url string;ok bool}{
 {"https://liveinternet.ru/robots.txt",true},{"http://liveinternet.ru/robots.txt",false},{"https://example.com/robots.txt",false},{"https://www.liveinternet.ru/",false},
 }{r,_:=http.NewRequest("GET",tc.url,nil);if (catalogRedirect(r,[]*http.Request{first})==nil)!=tc.ok{t.Fatal(tc)}}
}

func TestCatalogCurrentAutoTargets(t *testing.T){
 for _,tc:=range []struct{raw,want string}{
  {"https://www.liveinternet.ru/rating/ru/#geo=ru;group=auto;","https://www.liveinternet.ru/rating/ru/auto/"},
  {"https://www.liveinternet.ru/rating/ru/#geo=ru;group=auto;period=week;page=3","https://www.liveinternet.ru/rating/ru/auto/week.html?page=3"},
  {"https://www.liveinternet.ru/rating/ru/#geo=ru;","https://www.liveinternet.ru/rating/ru/"},
 }{
  j,e:=parseCatalogURL(tc.raw);if e!=nil{t.Fatal(tc.raw,e)}
  if got:=catalogTarget(j);got!=tc.want{t.Fatalf("%s: %s",tc.raw,got)}
 }
}


func TestRamblerFallbackParser(t *testing.T){
 raw:=[]byte(`<!doctype html><html><body>
 <a href="https://www.exist.ru/">Exist</a>
 <a href="https://www.zr.ru/">За рулем</a>
 <a href="https://ads.sber.ru/stat">Статистика</a>
 <a href="/navi?categoryId=1000&page=2">2</a>
 </body></html>`)
 sites,next,e:=parseRamblerCatalog(raw,fallbackAutoURL,2)
 if e!=nil{t.Fatal(e)}
 if strings.Join(sites,",")!="https://www.exist.ru,https://www.zr.ru"{t.Fatal(sites)}
 if next!="https://top100.rambler.ru/navi?categoryId=1000&page=2"{t.Fatal(next)}
}
