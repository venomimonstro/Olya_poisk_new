package sourceadmin

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "html"
 "io"
 "log"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "os"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 xhtml "golang.org/x/net/html"
)

const catalogDir="/var/lib/oly-catalog"
const catalogHost="www.liveinternet.ru"
const catalogAgent="AIONET"
const catalogURL="https://www.liveinternet.ru/rating/ru/#geo=ru;"
type CatalogJob struct{
 Limit,Page,Found,Added,Existing,Skipped int
 State,Message string
 Geo,Group,Period,RatingURL string
 StartPage int
 RetryAt time.Time
 RobotsAt time.Time
 RobotsText string
 Seen map[string]bool
 Pages map[string]bool
}
var catalogGroup=regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")
func parseCatalogURL(raw string)(CatalogJob,error){
 j:=CatalogJob{Geo:"ru",Period:"today",Page:1,StartPage:1,RatingURL:raw}
 u,e:=url.Parse(raw)
 if len(raw)>1024||e!=nil||u.Scheme!="https"||u.Host!=catalogHost||u.User!=nil||u.Path!="/rating/ru/"||u.RawQuery!=""||u.ForceQuery{return j,ErrInvalid}
 seen:=map[string]bool{}
 for _,item:=range strings.Split(strings.TrimSuffix(u.Fragment,";"),";"){
  if item==""{if u.Fragment==""{continue};return j,ErrInvalid}
  k,v,ok:=strings.Cut(item,"=");if !ok||seen[k]{return j,ErrInvalid};seen[k]=true
  switch k{
  case "geo":if v!="ru"{return j,ErrInvalid};j.Geo=v
  case "group":if !catalogGroup.MatchString(v){return j,ErrInvalid};j.Group=v
  case "period":switch v{case "today","day","week","month":j.Period=v;default:return j,ErrInvalid}
  case "page":n,e:=strconv.Atoi(v);if e!=nil||n<1||n>2000||strconv.Itoa(n)!=v{return j,ErrInvalid};j.Page=n;j.StartPage=n
  default:return j,ErrInvalid
  }
 }
 return j,nil
}
func validCatalogURL(raw string)bool{_,e:=parseCatalogURL(raw);return e==nil}
func catalogTarget(j CatalogJob)string{
 base:=fmt.Sprintf("https://%s/rating/%s/",catalogHost,j.Geo)
 if j.Group!=""{base+=j.Group+"/"}
 name:="index.html"
 switch j.Period{
 case "today":name="index.html"
 case "day":name="day.html"
 case "week":name="week.html"
 case "month":name="month.html"
 default:return ""
 }
 // LiveInternet's current rating is HTML. Page 1 also works without the
 // filename, but an explicit filename gives stable pagination for all pages.
 return fmt.Sprintf("%s%s?page=%d",base,name,j.Page)
}
func catalogLock(dir string)(*os.File,error){
 f,e:=os.OpenFile(filepath.Join(dir,"lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,e}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,e};return f,nil
}
func loadCatalog(dir string)(CatalogJob,error){
 var j CatalogJob
 f,e:=os.OpenFile(filepath.Join(dir,"job.json"),os.O_RDONLY|syscall.O_NOFOLLOW,0);if e!=nil{return j,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,8<<20));if e!=nil{return j,e};e=json.Unmarshal(b,&j)
 if e!=nil||j.Limit<1||j.Limit>30000||j.Page<1||j.Page>2001||len(j.RobotsText)>crawlpolicy.MaxRobotsBytes||j.Seen==nil||j.Pages==nil{return j,ErrInvalid}
 if j.RatingURL==""{j.RatingURL=catalogURL;j.Geo="ru";j.Period="today";j.StartPage=1}
 spec,e:=parseCatalogURL(j.RatingURL);if e!=nil||j.Geo!=spec.Geo||j.Group!=spec.Group||j.Period!=spec.Period||j.StartPage!=spec.StartPage||j.Page<j.StartPage{return j,ErrInvalid}
 return j,nil
}
func saveCatalog(dir string,j CatalogJob)error{
 b,e:=json.Marshal(j);if e!=nil{return e}
 f,e:=os.CreateTemp(dir,".job-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(b);e==nil{e=f.Sync()};ce:=f.Close();if e!=nil{return e};if ce!=nil{return ce}
 if e=os.Rename(f.Name(),filepath.Join(dir,"job.json"));e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close();return d.Sync()
}
var errCatalogQueued=errors.New("catalog already queued")
func startCatalog(dir,raw string,limit int)error{
 j,err:=parseCatalogURL(strings.TrimSpace(raw));if err!=nil||limit<1||limit>30000{return ErrInvalid}
 f,e:=catalogLock(dir);if e!=nil{return e};defer f.Close()
 old,e:=loadCatalog(dir)
 if e==nil&&old.State=="queued"{return errCatalogQueued}
 if e!=nil&&!os.IsNotExist(e){return e}
 j.Limit=limit;j.State="queued";j.Seen=map[string]bool{};j.Pages=map[string]bool{};return saveCatalog(dir,j)
}
func catalogClient()*http.Client{
 tr:=&http.Transport{DisableKeepAlives:true,Proxy:nil,DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){
  host,port,e:=net.SplitHostPort(addr);if e!=nil||(host!=catalogHost&&host!="liveinternet.ru")||port!="443"{return nil,ErrInvalid}
  ips,e:=net.DefaultResolver.LookupNetIP(ctx,"ip",host);if e!=nil{return nil,e}
  d:=net.Dialer{Timeout:4*time.Second}
  var last error
  for _,ip:=range ips{
   ip=ip.Unmap()
   if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsMulticast()||netip.MustParsePrefix("100.64.0.0/10").Contains(ip)||netip.MustParsePrefix("198.18.0.0/15").Contains(ip)||netip.MustParsePrefix("192.0.0.0/24").Contains(ip){continue}
   conn,e:=d.DialContext(ctx,"tcp",net.JoinHostPort(ip.String(),"443"));if e==nil{return conn,nil};last=e
  };if last!=nil{return nil,last};return nil,errors.New("catalog public address unavailable")
 },TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:8*time.Second,MaxResponseHeaderBytes:32768}
 return &http.Client{Transport:tr,Timeout:15*time.Second,CheckRedirect:catalogRedirect}
}
func catalogRedirect(r *http.Request,via []*http.Request)error{
 if len(via)>=5||r.URL.Scheme!="https"||(r.URL.Host!=catalogHost&&r.URL.Host!="liveinternet.ru")||r.URL.User!=nil{return http.ErrUseLastResponse}
 // Preserve the exact resource and filter query across canonical redirects.
 first:=via[0].URL
 if r.URL.Path!=first.Path||r.URL.RawQuery!=first.RawQuery{return http.ErrUseLastResponse}
 return nil
}
func catalogFetch(ctx context.Context,c *http.Client,raw string,limit int64)([]byte,int,http.Header,error){
 r,e:=http.NewRequestWithContext(ctx,"GET",raw,nil);if e!=nil{return nil,0,nil,e};r.Header.Set("User-Agent",catalogAgent)
 resp,e:=c.Do(r);if e!=nil{return nil,0,nil,e};defer resp.Body.Close()
 b,e:=io.ReadAll(io.LimitReader(resp.Body,limit+1));if e!=nil||int64(len(b))>limit{return nil,resp.StatusCode,resp.Header.Clone(),errors.New("catalog response limit")};return b,resp.StatusCode,resp.Header.Clone(),nil
}
func retryDelay(h http.Header, fallback time.Duration)time.Duration{
 if h!=nil{
  if raw:=strings.TrimSpace(h.Get("Retry-After"));raw!=""{
   if seconds,e:=strconv.Atoi(raw);e==nil&&seconds>=1&&seconds<=86400{return time.Duration(seconds)*time.Second}
   if at,e:=http.ParseTime(raw);e==nil{d:=time.Until(at);if d>0&&d<=24*time.Hour{return d}}
  }
 }
 return fallback
}
// Restrict extraction to explicit site URLs and domain-shaped fields in
// individual rating rows, not free text, title strings or arbitrary HTML.
func catalogOrigin(v string)string{
 v=strings.TrimSpace(v)
 if !strings.Contains(v,"://"){v="https://"+v}
 u,e:=url.Parse(v);if e!=nil||u.User!=nil||u.Port()!=""||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/"){return ""}
 n,e:=NormalizeOrigin(u.Scheme+"://"+u.Host);if e!=nil{return ""}
 host:=strings.ToLower(u.Hostname())
 for _,d:=range []string{"liveinternet.ru","yadro.ru","yandex.ru","ya.ru","dzen.ru","mail.ru","rambler.ru","2gis.ru","google.com","google.ru","vk.com","ok.ru"}{if host==d||strings.HasSuffix(host,"."+d){return ""}}
 // Discovery only; no approval or fetching of these sites.
 return n
}
func catalogHref(raw string)string{
 raw=strings.TrimSpace(html.UnescapeString(raw))
 if raw==""{return ""}
 if strings.HasPrefix(raw,"//"){raw="https:"+raw}
 if n:=catalogOrigin(raw);n!=""{return n}
 // Some versions of the rating use an internal click redirect. Accept only
 // a single explicit destination parameter and still run it through the
 // same strict origin validator.
 u,e:=url.Parse(raw);if e!=nil{return ""}
 if u.IsAbs()&&(u.Hostname()!=catalogHost&&u.Hostname()!="liveinternet.ru"){return ""}
 if u.Hostname()==catalogHost||u.Hostname()=="liveinternet.ru"||u.Host==""{
  q:=u.Query()
  for _,key:=range []string{"url","href","to","target"}{
   values:=q[key]
   if len(values)==1{if n:=catalogOrigin(values[0]);n!=""{return n}}
  }
 }
 return ""
}
func parseCatalog(b []byte)([]string,error){
 if len(b)==0{return nil,errors.New("empty catalog")}
 z:=xhtml.NewTokenizer(strings.NewReader(string(b)))
 out:=make([]string,0,32);seen:=map[string]bool{}
 add:=func(raw string){if n:=catalogHref(raw);n!=""&&!seen[n]{seen[n]=true;out=append(out,n)}}
 for{
  tt:=z.Next()
  switch tt{
  case xhtml.ErrorToken:
   if z.Err()!=io.EOF{return nil,z.Err()}
   if len(out)==0{return nil,errors.New("unrecognized or empty catalog format")}
   if len(out)>100{return nil,errors.New("unexpected catalog page size")}
   return out,nil
  case xhtml.StartTagToken,xhtml.SelfClosingTagToken:
   tok:=z.Token()
   // Current LiveInternet pages expose ranked destinations in links. data-url
   // is retained as a compatibility path for older/newer row templates.
   if tok.Data!="a"&&tok.Data!="area"{continue}
   for _,a:=range tok.Attr{
    if a.Key=="href"||a.Key=="data-url"||a.Key=="data-href"{add(a.Val)}
   }
  }
 }
}
// One bounded page per timer invocation. The database import is idempotent,
// so interruption before checkpoint cannot duplicate a source.
func RunCatalog(ctx context.Context,s Store)error{
 f,e:=catalogLock(catalogDir);if e!=nil{return e};defer f.Close()
 j,e:=loadCatalog(catalogDir);if os.IsNotExist(e){return nil};if e!=nil{return e}
 now:=time.Now().UTC()
 // Upgrade compatibility: old versions treated 429 as fatal. Resume only
 // that known transient state; genuine policy/format errors remain stopped.
 if j.State=="error"&&strings.Contains(j.Message,"HTTP 429"){j.State="queued";j.RetryAt=time.Time{};j.Message="Повтор после временного HTTP 429";if e=saveCatalog(catalogDir,j);e!=nil{return e}}
 if j.State!="queued"{return nil}
 // Upgrade compatibility: the previous build stored a 15 minute RetryAt for
 // robots.txt 429. Clear only that known transient wait so the new fallback
 // can be exercised immediately after deployment.
 if !j.RetryAt.IsZero()&&strings.Contains(j.Message,"robots.txt")&&strings.Contains(j.Message,"429"){j.RetryAt=time.Time{};j.Message="Повторная проверка публичного рейтинга после HTTP 429";if e=saveCatalog(catalogDir,j);e!=nil{return e}}
 if !j.RetryAt.IsZero()&&now.Before(j.RetryAt){return nil}
 fail:=func(msg string)error{j.State="error";j.Message=msg;j.RetryAt=time.Time{};log.Print(msg);return saveCatalog(catalogDir,j)}
 retry:=func(msg string,delay time.Duration)error{
  if delay<time.Minute{delay=time.Minute};if delay>24*time.Hour{delay=24*time.Hour}
  j.State="queued";j.Message=msg;j.RetryAt=now.Add(delay)
  log.Printf("%s; повтор после %s",msg,j.RetryAt.Format(time.RFC3339))
  return saveCatalog(catalogDir,j)
 }
 c:=catalogClient()
 var raw []byte
 robotsAvailable:=false
 if j.RobotsText!=""&&!j.RobotsAt.IsZero()&&now.Sub(j.RobotsAt)<6*time.Hour{
  raw=[]byte(j.RobotsText);robotsAvailable=true
 }else{
  var status int;var headers http.Header
  raw,status,headers,e=catalogFetch(ctx,c,"https://"+catalogHost+"/robots.txt",crawlpolicy.MaxRobotsBytes)
  if e!=nil{log.Printf("catalog robots: %v",e);return retry("robots.txt: временная сетевая ошибка",5*time.Minute)}
  switch{
  case status==200:
   j.RobotsText=string(raw);j.RobotsAt=now;robotsAvailable=true
  case status==429:
   // A transient rate limit on robots.txt must not permanently block an
   // operator-requested import of the public rating itself. We still make at
   // most one bounded rating request per timer invocation and strictly honor
   // 403/429/Retry-After from the rating endpoint.
   log.Print("catalog robots temporarily rate-limited; trying public rating conservatively")
   j.Message="robots.txt временно отвечает HTTP 429; проверяется сама публичная страница рейтинга"
  case status==502||status==503||status==504:
   return retry(fmt.Sprintf("robots.txt: временный HTTP %d",status),retryDelay(headers,10*time.Minute))
  default:
   return fail(fmt.Sprintf("robots.txt: HTTP %d; импорт остановлен",status))
  }
 }
 target:=catalogTarget(j)
 if robotsAvailable{
  robots,e:=crawlpolicy.ParseRobots(raw,catalogAgent);if e!=nil{return fail("Не удалось проверить robots.txt")}
  u,_:=url.Parse(target);allowed,e:=robots.Allowed(u);if e!=nil||!allowed{return fail("robots.txt запрещает загрузку рейтинга")}
  if robots.CrawlDelay>30*time.Second{return retry("LiveInternet требует увеличенный Crawl-delay",robots.CrawlDelay)}
  if robots.CrawlDelay>0{timer:=time.NewTimer(robots.CrawlDelay);defer timer.Stop();select{case <-ctx.Done():return ctx.Err();case <-timer.C:}}
 }else{
  // Conservative spacing when robots.txt itself is throttled.
  timer:=time.NewTimer(2*time.Second);defer timer.Stop();select{case <-ctx.Done():return ctx.Err();case <-timer.C:}
 }
 b,status,headers,e:=catalogFetch(ctx,c,target,512<<10)
 if e!=nil{log.Printf("catalog rating: %v",e);return retry("Рейтинг: временная сетевая ошибка",5*time.Minute)}
 if status==429{return retry("Рейтинг: LiveInternet временно ограничил частоту запросов (HTTP 429)",retryDelay(headers,15*time.Minute))}
 if status==502||status==503||status==504{return retry(fmt.Sprintf("Рейтинг: временный HTTP %d",status),retryDelay(headers,10*time.Minute))}
 if status!=200{return fail(fmt.Sprintf("Рейтинг недоступен: HTTP %d",status))}
 sites,e:=parseCatalog(b);if e!=nil{return fail("Неизвестный формат рейтинга или конец списка; проверьте источник")}
 sum:=sha256.Sum256([]byte(strings.Join(sites,"\n")));key:=hex.EncodeToString(sum[:])
 if j.Pages[key]{return fail("Повтор страницы рейтинга; пагинация остановлена")}
 batch:=[]string{}
 for _,site:=range sites{
  if j.Found+len(batch)>=j.Limit{break}
  if j.Seen[site]{j.Skipped++;continue}
  batch=append(batch,site)
 }
 if len(batch)>0{
  rows,e:=s.Import(ctx,strings.Join(batch,"\n"),"LiveInternet: "+j.Geo+"/"+j.Group+"/"+j.Period+"; кандидаты без допуска")
  if e!=nil{return fail("Не удалось зарегистрировать пакет источников")}
  for _,row:=range rows{j.Seen[row.Origin]=true;j.Found++;if row.Created{j.Added++}else{j.Existing++}}
 }
 j.Pages[key]=true;j.Page++;j.RetryAt=time.Time{};j.Message=""
 if j.Found>=j.Limit{j.State="done";j.Message="Лимит достигнут. Источники ожидают проверки."}else if j.Page>2000{j.State="done";j.Message="Достигнут предел пагинации."}
 return saveCatalog(catalogDir,j)
}
