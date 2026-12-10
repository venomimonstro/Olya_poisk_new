package sourceadmin
import("testing";"strings";"errors";"net/http";"context";"time")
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
 j.Page=2;j.NextURL="https://www.liveinternet.ru/rating/ru/auto/month.html?page=2";if e=saveCatalog(dir,j);e!=nil{t.Fatal(e)}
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
  {"https://www.liveinternet.ru/rating/ru/#geo=ru;group=auto;period=week;page=3",""},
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

func TestCatalogNextLink(t *testing.T){
 j,e:=parseCatalogURL("https://www.liveinternet.ru/rating/ru/#geo=ru;group=auto;")
 if e!=nil{t.Fatal(e)}
 b:=[]byte("<a href='https://evil.org/?page=2'>wrong host</a><a href='/rating/ru/media/?page=2'>wrong group</a><a href='#geo=ru;group=auto;page=2'>client fragment</a><a href='?page=2'>2</a>")
 next:=catalogNextURL(j,b,catalogTarget(j))
 if next!="https://www.liveinternet.ru/rating/ru/auto/?page=2"{t.Fatal(next)}
 j.Page=2;j.NextURL=next
 if catalogTarget(j)!=next{t.Fatal(catalogTarget(j))}
}
type catalogTestImporter struct{calls int;fail bool}
func(s *catalogTestImporter)Import(_ context.Context,raw,reason string)([]Imported,error){
 s.calls++
 if s.fail{return nil,ErrInvalid}
 var out []Imported
 for i,n:=range strings.Split(raw,"\n"){out=append(out,Imported{Origin:n,ID:int64(i+1),Created:true})}
 return out,nil
}
func TestCatalogSnapshotCheckpoint(t *testing.T){
 dir:=t.TempDir()
 if e:=startCatalog(dir,catalogURL,3);e!=nil{t.Fatal(e)}
 j,e:=loadCatalog(dir);if e!=nil{t.Fatal(e)}
 cooldown:=time.Now().UTC().Add(time.Hour)
 j.RetryAt=cooldown
 if e=saveCatalog(dir,j);e!=nil{t.Fatal(e)}
 s:=&catalogTestImporter{fail:true}
 if e=importCatalogSnapshot(context.Background(),s,dir,1,"/stat/example.com/\n/stat/example.org/");e==nil{t.Fatal("failed registration accepted")}
 j,e=loadCatalog(dir);if e!=nil||j.Page!=1||j.Found!=0{t.Fatal(j,e)}
 s.fail=false
 if e=importCatalogSnapshot(context.Background(),s,dir,1,"/stat/example.com/\n/stat/example.org/");e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||j.Found!=2||j.Added!=2||j.Page!=2||j.State!="needs_snapshot"||!j.RetryAt.Equal(cooldown){t.Fatal(j,e)}
 if e=controlCatalog(dir,"retry");e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||!j.RetryAt.Equal(cooldown)||j.State!="needs_snapshot"{t.Fatal(j,e)}
 if e=importCatalogSnapshot(context.Background(),s,dir,2,"/stat/example.com/\n/stat/example.org/");e==nil{t.Fatal("duplicate page accepted")}
 if e=importCatalogSnapshot(context.Background(),s,dir,2,"/stat/example.net/");e!=nil{t.Fatal(e)}
 j,e=loadCatalog(dir);if e!=nil||j.State!="done"||j.Found!=3||j.Added!=3||j.Page!=3{t.Fatal(j,e)}
}
func TestCatalogRetryAfter(t *testing.T){
 if got:=retryDelay(http.Header{"Retry-After":[]string{"3600"}},15*time.Minute);got!=time.Hour{t.Fatal(got)}
 if got:=retryDelay(http.Header{"Retry-After":[]string{"1"}},15*time.Minute);got!=15*time.Minute{t.Fatal(got)}
}

func TestCatalogPublicStatisticsHosts(t *testing.T){
 for _,tc:=range []struct{raw,want string}{
  {"https://www2.liveinternet.ru/stat/3dnews.ru/display/summary.pdf?date=2025-12","https://3dnews.ru"},
  {"//www1.liveinternet.ru/stat/example.org/index.html","https://example.org"},
  {"https://www2.liveinternet.ru.evil.org/stat/example.org/",""},
  {"https://www2.liveinternet.ru:443/stat/example.org/",""},
  {"https://www2.liveinternet.ru/stat/groups/li/visitors.html",""},
 }{if got:=catalogStatOrigin(tc.raw);got!=tc.want{t.Fatal(tc.raw,got)}}
}
