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
const fallbackHost="top100.rambler.ru"
const catalogAgent="AIONET"
const catalogURL="https://www.liveinternet.ru/rating/ru/#geo=ru;"
const fallbackAutoURL="https://top100.rambler.ru/navi?categoryId=1000"
type CatalogJob struct{
 Limit,Page,Found,Added,Existing,Skipped int
 State,Message string
 Geo,Group,Period,RatingURL string
 StartPage int
 Provider,NextURL string
 RetryAt time.Time
 RobotsAt,FallbackRobotsAt time.Time
 RobotsText,FallbackRobotsText string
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
 if e!=nil||j.Limit<1||j.Limit>30000||j.Page<1||j.Page>2001||len(j.RobotsText)>crawlpolicy.MaxRobotsBytes||len(j.FallbackRobotsText)>crawlpolicy.MaxRobotsBytes||len(j.NextURL)>2048||j.Seen==nil||j.Pages==nil{return j,ErrInvalid}
 if j.RatingURL==""{j.RatingURL=catalogURL;j.Geo="ru";j.Period="today";j.StartPage=1}
 if j.Provider==""{j.Provider="liveinternet"}
 if j.Provider!="liveinternet"&&j.Provider!="rambler"{return j,ErrInvalid}
 spec,e:=parseCatalogURL(j.RatingURL);if e!=nil||j.Geo!=spec.Geo||j.Group!=spec.Group||j.Period!=spec.Period||j.StartPage!=spec.StartPage||j.Page<j.StartPage{return j,ErrInvalid}
 if j.Provider=="rambler"{
  if j.Group!="auto"{return j,ErrInvalid}
  if j.NextURL!=""{u,e:=url.Parse(j.NextURL);if e!=nil||u.Scheme!="https"||u.Host!=fallbackHost||u.Path!="/navi"||u.User!=nil||u.Fragment!=""{return j,ErrInvalid}}
 }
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
func controlCatalog(dir,action string)error{
 if action!="retry"&&action!="cancel"{return ErrInvalid}
 f,e:=catalogLock(dir);if e!=nil{return e};defer f.Close()
 j,e:=loadCatalog(dir);if e!=nil{return e}
 switch action{
 case "retry":
  j.State="queued";j.RetryAt=time.Time{}
  if j.Group=="auto"&&j.Provider=="liveinternet"&&strings.Contains(j.Message,"429"){j.Provider="rambler";j.NextURL=fallbackAutoURL}
  j.Message="Повтор запрошен оператором"
 case "cancel":
  j.State="cancelled";j.RetryAt=time.Time{};j.Message="Импорт отменён оператором"
 }
 return saveCatalog(dir,j)
}
func startCatalog(dir,raw string,limit int)error{
 j,err:=parseCatalogURL(strings.TrimSpace(raw));if err!=nil||limit<1||limit>30000{return ErrInvalid}
 f,e:=catalogLock(dir);if e!=nil{return e};defer f.Close()
 old,e:=loadCatalog(dir)
 if e==nil&&old.State=="queued"{return errCatalogQueued}
 if e!=nil&&!os.IsNotExist(e){return e}
 j.Limit=limit;j.State="queued";j.Provider="liveinternet";j.Seen=map[string]bool{};j.Pages=map[string]bool{};return saveCatalog(dir,j)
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
func ramblerClient()*http.Client{
 tr:=&http.Transport{DisableKeepAlives:true,Proxy:nil,DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){
  host,port,e:=net.SplitHostPort(addr);if e!=nil||host!=fallbackHost||port!="443"{return nil,ErrInvalid}
  ips,e:=net.DefaultResolver.LookupNetIP(ctx,"ip",host);if e!=nil{return nil,e}
  d:=net.Dialer{Timeout:4*time.Second};var last error
  for _,ip:=range ips{
   ip=ip.Unmap()
   if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsMulticast()||netip.MustParsePrefix("100.64.0.0/10").Contains(ip)||netip.MustParsePrefix("198.18.0.0/15").Contains(ip)||netip.MustParsePrefix("192.0.0.0/24").Contains(ip){continue}
   conn,e:=d.DialContext(ctx,"tcp",net.JoinHostPort(ip.String(),"443"));if e==nil{return conn,nil};last=e
  }
  if last!=nil{return nil,last};return nil,errors.New("fallback catalog public address unavailable")
 },TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:8*time.Second,MaxResponseHeaderBytes:32768}
 return &http.Client{Transport:tr,Timeout:15*time.Second,CheckRedirect:func(r *http.Request,via []*http.Request)error{
  if len(via)>=4||r.URL.Scheme!="https"||r.URL.Host!=fallbackHost||r.URL.User!=nil{return http.ErrUseLastResponse}
  return nil
 }}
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
 for _,d:=range []string{"liveinternet.ru","yadro.ru","yandex.ru","ya.ru","dzen.ru","mail.ru","rambler.ru","sber.ru","medium.com","2gis.ru","google.com","google.ru","vk.com","ok.ru"}{if host==d||strings.HasSuffix(host,"."+d){return ""}}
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
func parseRamblerCatalog(b []byte,current string,nextPage int)([]string,string,error){
 if len(b)==0||nextPage<2{return nil,"",errors.New("empty fallback catalog")}
 base,e:=url.Parse(current);if e!=nil||base.Scheme!="https"||base.Host!=fallbackHost{return nil,"",ErrInvalid}
 z:=xhtml.NewTokenizer(strings.NewReader(string(b)))
 out:=make([]string,0,32);seen:=map[string]bool{};next:=""
 inAnchor:=false;href:="";var label strings.Builder
 finish:=func(){
  if !inAnchor{return}
  raw:=strings.TrimSpace(html.UnescapeString(href))
  if raw!=""{
   u,e:=url.Parse(raw)
   if e==nil{
    u=base.ResolveReference(u)
    if n:=catalogOrigin(u.String());n!=""&&!seen[n]{seen[n]=true;out=append(out,n)}
    if next==""&&u.Scheme=="https"&&u.Host==fallbackHost&&u.Path=="/navi"&&strings.TrimSpace(label.String())==strconv.Itoa(nextPage){next=u.String()}
   }
  }
  inAnchor=false;href="";label.Reset()
 }
 for{
  tt:=z.Next()
  switch tt{
  case xhtml.ErrorToken:
   finish()
   if z.Err()!=io.EOF{return nil,"",z.Err()}
   if len(out)==0{return nil,"",errors.New("empty fallback catalog")}
   if len(out)>100{return nil,"",errors.New("unexpected fallback page size")}
   return out,next,nil
  case xhtml.StartTagToken:
   tok:=z.Token()
   if tok.Data=="a"{finish();inAnchor=true;for _,a:=range tok.Attr{if a.Key=="href"{href=a.Val}}}
  case xhtml.TextToken:
   if inAnchor&&label.Len()<64{label.WriteString(string(z.Text()))}
  case xhtml.EndTagToken:
   tok:=z.Token();if tok.Data=="a"{finish()}
  }
 }
}
func importCatalogSites(ctx context.Context,s Store,j *CatalogJob,sites []string,provider string)error{
 batch:=[]string{}
 for _,site:=range sites{
  if j.Found+len(batch)>=j.Limit{break}
  if j.Seen[site]{j.Skipped++;continue}
  batch=append(batch,site)
 }
 if len(batch)==0{return nil}
 rows,e:=s.Import(ctx,strings.Join(batch,"\n"),provider+": "+j.Geo+"/"+j.Group+"/"+j.Period+"; кандидаты без допуска")
 if e!=nil{return e}
 for _,row:=range rows{j.Seen[row.Origin]=true;j.Found++;if row.Created{j.Added++}else{j.Existing++}}
 return nil
}
// One bounded page per timer invocation. The database import is idempotent,
// so interruption before checkpoint cannot duplicate a source.
func RunCatalog(ctx context.Context,s Store)error{
 f,e:=catalogLock(catalogDir);if e!=nil{return e};defer f.Close()
 j,e:=loadCatalog(catalogDir);if os.IsNotExist(e){return nil};if e!=nil{return e}
 now:=time.Now().UTC()
 if j.State=="error"&&strings.Contains(j.Message,"HTTP 429"){j.State="queued";j.RetryAt=time.Time{};j.Message="Повтор после временного HTTP 429";if e=saveCatalog(catalogDir,j);e!=nil{return e}}
 if j.State!="queued"{return nil}
 // Existing auto jobs created by the previous LiveInternet-only build must not
 // remain trapped behind a persisted 15 minute rate-limit delay.
 if j.Provider=="liveinternet"&&j.Group=="auto"&&strings.Contains(j.Message,"LiveInternet")&&strings.Contains(j.Message,"429"){
  j.Provider="rambler";j.NextURL=fallbackAutoURL;j.RetryAt=time.Time{};j.Message="LiveInternet ограничил запросы; автоматически переключено на Rambler Top100 (Авто и мото)"
  if e=saveCatalog(catalogDir,j);e!=nil{return e}
 }
 if !j.RetryAt.IsZero()&&now.Before(j.RetryAt){return nil}
 fail:=func(msg string)error{j.State="error";j.Message=msg;j.RetryAt=time.Time{};log.Print(msg);return saveCatalog(catalogDir,j)}
 retry:=func(msg string,delay time.Duration)error{
  if delay<time.Minute{delay=time.Minute};if delay>24*time.Hour{delay=24*time.Hour}
  j.State="queued";j.Message=msg;j.RetryAt=now.Add(delay)
  log.Printf("%s; повтор после %s",msg,j.RetryAt.Format(time.RFC3339))
  return saveCatalog(catalogDir,j)
 }
 finishPage:=func(sites []string,key,next,provider string)error{
  if j.Pages[key]{return fail("Повтор страницы каталога; пагинация остановлена")}
  if e:=importCatalogSites(ctx,s,&j,sites,provider);e!=nil{return fail("Не удалось зарегистрировать пакет источников")}
  j.Pages[key]=true;j.Page++;j.RetryAt=time.Time{};j.Message="";j.NextURL=next
  if j.Found>=j.Limit{j.State="done";j.Message="Лимит достигнут. Источники ожидают проверки."}else if provider=="Rambler Top100"&&next==""{j.State="done";j.Message="Резервный каталог закончился. Источники ожидают проверки."}else if j.Page>2000{j.State="done";j.Message="Достигнут предел пагинации."}
  return saveCatalog(catalogDir,j)
 }
 if j.Provider=="rambler"{
  target:=j.NextURL;if target==""{target=fallbackAutoURL}
  c:=ramblerClient()
  // Respect Rambler robots policy; a missing robots file is treated as no rules.
  if j.FallbackRobotsText==""||j.FallbackRobotsAt.IsZero()||now.Sub(j.FallbackRobotsAt)>=6*time.Hour{
   raw,status,h,e:=catalogFetch(ctx,c,"https://"+fallbackHost+"/robots.txt",crawlpolicy.MaxRobotsBytes)
   if e!=nil{return retry("Rambler robots.txt: временная сетевая ошибка",5*time.Minute)}
   switch status{
   case 200:j.FallbackRobotsText=string(raw);j.FallbackRobotsAt=now
   case 404:j.FallbackRobotsText="User-agent: *\nAllow: /\n";j.FallbackRobotsAt=now
   case 429:return retry("Rambler robots.txt: HTTP 429",retryDelay(h,15*time.Minute))
   default:if status>=500&&status<=599{return retry(fmt.Sprintf("Rambler robots.txt: временный HTTP %d",status),10*time.Minute)};return fail(fmt.Sprintf("Rambler robots.txt: HTTP %d",status))
   }
  }
  robots,e:=crawlpolicy.ParseRobots([]byte(j.FallbackRobotsText),catalogAgent);if e!=nil{return fail("Не удалось проверить Rambler robots.txt")}
  u,_:=url.Parse(target);allowed,e:=robots.Allowed(u);if e!=nil||!allowed{return fail("Rambler robots.txt запрещает загрузку рейтинга")}
  b,status,h,e:=catalogFetch(ctx,c,target,768<<10)
  if e!=nil{return retry("Rambler Top100: временная сетевая ошибка",5*time.Minute)}
  if status==429{return retry("Rambler Top100 временно ограничил частоту запросов (HTTP 429)",retryDelay(h,15*time.Minute))}
  if status>=500&&status<=599{return retry(fmt.Sprintf("Rambler Top100: временный HTTP %d",status),10*time.Minute)}
  if status!=200{return fail(fmt.Sprintf("Rambler Top100 недоступен: HTTP %d",status))}
  sites,next,e:=parseRamblerCatalog(b,target,j.Page+1);if e!=nil{return fail("Не удалось разобрать резервный каталог Rambler Top100")}
  sum:=sha256.Sum256([]byte("rambler\n"+strings.Join(sites,"\n")));return finishPage(sites,hex.EncodeToString(sum[:]),next,"Rambler Top100")
 }

 c:=catalogClient()
 var raw []byte;robotsAvailable:=false
 if j.RobotsText!=""&&!j.RobotsAt.IsZero()&&now.Sub(j.RobotsAt)<6*time.Hour{raw=[]byte(j.RobotsText);robotsAvailable=true}else{
  var status int;var h http.Header
  raw,status,h,e=catalogFetch(ctx,c,"https://"+catalogHost+"/robots.txt",crawlpolicy.MaxRobotsBytes)
  if e!=nil{return retry("LiveInternet robots.txt: временная сетевая ошибка",5*time.Minute)}
  switch{
  case status==200:j.RobotsText=string(raw);j.RobotsAt=now;robotsAvailable=true
  case status==429:log.Print("LiveInternet robots.txt rate-limited; trying rating once")
  case status>=500&&status<=599:return retry(fmt.Sprintf("LiveInternet robots.txt: временный HTTP %d",status),retryDelay(h,10*time.Minute))
  default:return fail(fmt.Sprintf("LiveInternet robots.txt: HTTP %d",status))
  }
 }
 target:=catalogTarget(j)
 if robotsAvailable{
  robots,e:=crawlpolicy.ParseRobots(raw,catalogAgent);if e!=nil{return fail("Не удалось проверить LiveInternet robots.txt")}
  u,_:=url.Parse(target);allowed,e:=robots.Allowed(u);if e!=nil||!allowed{return fail("LiveInternet robots.txt запрещает загрузку рейтинга")}
  if robots.CrawlDelay>30*time.Second{return retry("LiveInternet требует увеличенный Crawl-delay",robots.CrawlDelay)}
  if robots.CrawlDelay>0{timer:=time.NewTimer(robots.CrawlDelay);defer timer.Stop();select{case <-ctx.Done():return ctx.Err();case <-timer.C:}}
 }
 b,status,h,e:=catalogFetch(ctx,c,target,512<<10)
 if e!=nil{return retry("LiveInternet: временная сетевая ошибка",5*time.Minute)}
 if status==429&&j.Group=="auto"{
  j.Provider="rambler";j.NextURL=fallbackAutoURL;j.RetryAt=time.Time{};j.Message="LiveInternet ограничил запросы; автоматически переключено на Rambler Top100 (Авто и мото)"
  log.Print(j.Message)
  if e=saveCatalog(catalogDir,j);e!=nil{return e}
  // The next timer tick will use the fallback without another LiveInternet request.
  return nil
 }
 if status==429{return retry("LiveInternet временно ограничил частоту запросов (HTTP 429)",retryDelay(h,15*time.Minute))}
 if status>=500&&status<=599{return retry(fmt.Sprintf("LiveInternet: временный HTTP %d",status),10*time.Minute)}
 if status!=200{return fail(fmt.Sprintf("LiveInternet недоступен: HTTP %d",status))}
 sites,e:=parseCatalog(b);if e!=nil{return fail("Неизвестный формат LiveInternet или конец списка")}
 sum:=sha256.Sum256([]byte("liveinternet\n"+strings.Join(sites,"\n")));return finishPage(sites,hex.EncodeToString(sum[:]),"","LiveInternet")
}
