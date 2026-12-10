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
 Failures int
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
func catalogBase(j CatalogJob)string{
 base:="https://"+catalogHost+"/rating/"+j.Geo+"/"
 if j.Group!=""{base+=j.Group+"/"}
 return base
}
func catalogPeriodPath(j CatalogJob)string{
 base:=catalogBase(j)
 switch j.Period{
 case "today":return base
 case "day":return base+"day.html"
 case "week":return base+"week.html"
 case "month":return base+"month.html"
 default:return ""
 }
}
// Accept only an explicit link for the same category, period and exact next page.
func validCatalogPageLink(j CatalogJob,raw string,page int)bool{
 if page<1||page>2000||len(raw)>2048{return false}
 u,e:=url.Parse(raw)
 if e!=nil||u.Scheme!="https"||u.Host!=catalogHost||u.User!=nil||u.Fragment!=""{return false}
 base:=catalogPeriodPath(j)
 v:=u.Scheme+"://"+u.Host+u.Path
 if v!=base&&(j.Period!="today"||v!=base+"index.html"){return false}
 q,e:=url.ParseQuery(u.RawQuery)
 return e==nil&&len(q)==1&&len(q["page"])==1&&q.Get("page")==strconv.Itoa(page)
}
func catalogTarget(j CatalogJob)string{
 if j.NextURL!=""&&validCatalogPageLink(j,j.NextURL,j.Page){return j.NextURL}
 if j.Page==1{return catalogPeriodPath(j)}
 return ""
}
func catalogNextURL(j CatalogJob,b []byte,current string)string{
 base,e:=url.Parse(current);if e!=nil{return ""}
 z:=xhtml.NewTokenizer(strings.NewReader(string(b)))
 for{
  switch z.Next(){
  case xhtml.ErrorToken:return ""
  case xhtml.StartTagToken,xhtml.SelfClosingTagToken:
   tok:=z.Token();if tok.Data!="a"&&tok.Data!="link"{continue}
   for _,a:=range tok.Attr{
    if a.Key!="href"{continue}
    u,e:=url.Parse(a.Val);if e!=nil{continue}
    next:=base.ResolveReference(u).String()
    if validCatalogPageLink(j,next,j.Page+1){return next}
   }
  }
 }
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
 if j.Failures<0||j.Failures>7{return j,ErrInvalid}
 if j.Provider=="liveinternet"&&j.NextURL!=""&&!validCatalogPageLink(j,j.NextURL,j.Page){return j,ErrInvalid}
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
  if j.State=="done"||j.Found>=j.Limit||j.Provider!="liveinternet"{return ErrInvalid}
  if !j.RetryAt.IsZero()&&time.Now().Before(j.RetryAt){return nil}
  j.State="queued";j.Message="Повтор запрошен оператором; ограничения источника сохраняются"
 case "cancel":
  j.State="cancelled";j.Message="Импорт отменён оператором"
 }
 return saveCatalog(dir,j)
}
func startCatalog(dir,raw string,limit int)error{
 j,err:=parseCatalogURL(strings.TrimSpace(raw));if err!=nil||limit<1||limit>30000{return ErrInvalid}
 f,e:=catalogLock(dir);if e!=nil{return e};defer f.Close()
 old,e:=loadCatalog(dir)
 if e==nil&&old.State=="queued"{return errCatalogQueued}
 if e!=nil&&!os.IsNotExist(e){return e}
 j.Limit=limit;j.State="queued";j.Provider="liveinternet";j.Seen=map[string]bool{};j.Pages=map[string]bool{}
 // A new task must not clear an existing provider cooldown.
 if e==nil&&old.Provider=="liveinternet"&&time.Now().Before(old.RetryAt){j.RetryAt=old.RetryAt;j.Failures=old.Failures;j.Message="Ожидание окончания ограничения LiveInternet"}
 return saveCatalog(dir,j)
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
 if resp.StatusCode!=http.StatusOK{return nil,resp.StatusCode,resp.Header.Clone(),nil}
 b,e:=io.ReadAll(io.LimitReader(resp.Body,limit+1));if e!=nil||int64(len(b))>limit{return nil,resp.StatusCode,resp.Header.Clone(),errors.New("catalog response limit")};return b,resp.StatusCode,resp.Header.Clone(),nil
}
func retryDelay(h http.Header,fallback time.Duration)time.Duration{
 raw:=strings.TrimSpace(h.Get("Retry-After"))
 if seconds,e:=strconv.ParseInt(raw,10,64);e==nil&&seconds>0{
  if seconds>int64((1<<63-1)/time.Second){return time.Duration(1<<63-1)}
  if d:=time.Duration(seconds)*time.Second;d>fallback{return d}
 }
 if at,e:=http.ParseTime(raw);e==nil{if d:=time.Until(at);d>fallback{return d}}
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
// A statistics URL is evidence of a rating entry, unlike a random footer link.
func catalogStatOrigin(raw string)string{
 u,e:=url.Parse(strings.TrimSpace(raw));if e!=nil||u.User!=nil{return ""}
 // Statistics links can use LiveInternet's separate public stats host.
 // These aliases are parsed as data only, never added to the HTTP allowlist.
 if u.Host!=""{
  if u.Scheme!=""&&u.Scheme!="https"&&u.Scheme!="http"{return ""}
  switch strings.ToLower(u.Host){
  case "liveinternet.ru","www.liveinternet.ru","www1.liveinternet.ru","www2.liveinternet.ru":
  default:return ""
  }
 }
 if u.Host==""&&u.Scheme!=""{return ""}
 if !strings.HasPrefix(u.Path,"/stat/"){return ""}
 domain,_,_:=strings.Cut(strings.TrimPrefix(u.Path,"/stat/"),"/")
 if !strings.Contains(domain,"."){return ""}
 return catalogOrigin(domain)
}
func parseCatalog(b []byte)([]string,error){
 if len(b)==0||len(b)>768<<10{return nil,ErrInvalid}
 z:=xhtml.NewTokenizer(strings.NewReader(string(b)))
 out:=make([]string,0,32);seen:=map[string]bool{}
 add:=func(raw string){if n:=catalogStatOrigin(raw);n!=""&&!seen[n]{seen[n]=true;out=append(out,n)}}
 for{
  switch z.Next(){
  case xhtml.ErrorToken:
   if z.Err()!=io.EOF{return nil,z.Err()}
   if len(out)==0{return nil,errors.New("нет ссылок статистики сайтов: пустая JS-оболочка или изменившийся формат")}
   if len(out)>100{return nil,ErrInvalid}
   return out,nil
  case xhtml.StartTagToken,xhtml.SelfClosingTagToken:
   tok:=z.Token()
   if tok.Data!="a"&&tok.Data!="area"{continue}
   for _,a:=range tok.Attr{if a.Key=="href"||a.Key=="data-href"||a.Key=="data-url"{add(a.Val)}}
  }
 }
}
// Snapshot import is local data processing, not a second network client.
// The pasted input may contain HTML or an operator-reviewed list of links.
func parseCatalogSnapshot(raw string)([]string,error){
 raw=strings.TrimSpace(raw)
 if len(raw)==0||len(raw)>48<<10{return nil,ErrInvalid}
 if strings.HasPrefix(raw,"<"){return parseCatalog([]byte(raw))}
 out:=make([]string,0,32);seen:=map[string]bool{}
 for _,line:=range strings.Split(raw,"\n"){
  line=strings.TrimSpace(line);if line==""{continue}
  n:=catalogStatOrigin(line)
  if n==""{n=catalogOrigin(line)}
  if n==""||seen[n]{continue}
  seen[n]=true;out=append(out,n)
  if len(out)>100{return nil,ErrInvalid}
 }
 if len(out)==0{return nil,ErrInvalid}
 return out,nil
}
type catalogImporter interface{Import(context.Context,string,string)([]Imported,error)}
func importCatalogSnapshot(ctx context.Context,s catalogImporter,dir string,page int,raw string)error{
 sites,e:=parseCatalogSnapshot(raw);if e!=nil{return e}
 f,e:=catalogLock(dir);if e!=nil{return e};defer f.Close()
 j,e:=loadCatalog(dir);if e!=nil{return e}
 if j.State=="done"||j.State=="cancelled"||j.Found>=j.Limit||page!=j.Page||page<1||page>2000{return ErrInvalid}
 if j.Provider!="liveinternet"{
  if j.Found!=0{return ErrInvalid}
  j.Provider="liveinternet";j.NextURL=""
 }
 // Never advance page on a duplicate or failed registration.
 sum:=sha256.Sum256([]byte("liveinternet\n"+strings.Join(sites,"\n")));key:=hex.EncodeToString(sum[:])
 if j.Pages[key]{return ErrInvalid}
 before:=j.Found
 if e=importCatalogSites(ctx,s,&j,sites,"LiveInternet (снимок оператора)");e!=nil{return e}
 if j.Found==before{return ErrInvalid}
 j.Pages[key]=true;j.Page++;j.NextURL=""
 j.State="needs_snapshot";j.Message="Страница импортирована. Можно загрузить следующую сохранённую страницу."
 if j.Found>=j.Limit||j.Page>2000{j.State="done";j.Message="Импорт завершён. Источники ожидают проверки."}
 return saveCatalog(dir,j)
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
func importCatalogSites(ctx context.Context,s catalogImporter,j *CatalogJob,sites []string,provider string)error{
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
 if j.State!="queued"{return nil}
 if j.Provider!="liveinternet"{
  if j.Found==0{j.Provider="liveinternet";j.NextURL=""}
  j.State="needs_snapshot";j.Message="Автоматическая подмена выбранного каталога отключена. Используйте сохранённую страницу LiveInternet или создайте новое задание."
  return saveCatalog(catalogDir,j)
 }
 if !j.RetryAt.IsZero()&&now.Before(j.RetryAt){return nil}
 stop:=func(msg string)error{j.State="needs_snapshot";j.Message=msg;log.Print(msg);return saveCatalog(catalogDir,j)}
 retry:=func(msg string,h http.Header,base time.Duration)error{
  if j.Failures<7{j.Failures++}
  delay:=base*time.Duration(1<<uint(j.Failures-1));if delay>24*time.Hour{delay=24*time.Hour}
  delay=retryDelay(h,delay)
  j.RetryAt=time.Now().UTC().Add(delay);j.State="queued";j.Message=msg
  if strings.Contains(msg,"HTTP 429"){j.State="needs_snapshot";j.Message=msg+". Источник ограничил доступ. Загрузите сохранённый HTML или возобновите импорт после указанного срока."}
  log.Printf("%s; повтор после %s",msg,j.RetryAt.Format(time.RFC3339))
  return saveCatalog(catalogDir,j)
 }
 if j.Found>=j.Limit||j.Page>2000{j.State="done";return saveCatalog(catalogDir,j)}
 c:=catalogClient()
 var raw []byte
 if !j.RobotsAt.IsZero()&&!j.RobotsAt.After(now)&&now.Sub(j.RobotsAt)<6*time.Hour{raw=[]byte(j.RobotsText)}else{
  var status int;var h http.Header
  raw,status,h,e=catalogFetch(ctx,c,"https://"+catalogHost+"/robots.txt",crawlpolicy.MaxRobotsBytes)
  if e!=nil{return retry("LiveInternet robots.txt: временная сетевая ошибка",h,5*time.Minute)}
  if status==429||status>=500&&status<=599{return retry(fmt.Sprintf("LiveInternet robots.txt: HTTP %d; запрос рейтинга отложен",status),h,15*time.Minute)}
  if status!=200{return stop(fmt.Sprintf("LiveInternet robots.txt: HTTP %d; автоматический импорт остановлен",status))}
  j.RobotsText=string(raw);j.RobotsAt=now
 }
 robots,e:=crawlpolicy.ParseRobots(raw,catalogAgent);if e!=nil{return stop("Не удалось проверить robots.txt LiveInternet")}
 target:=catalogTarget(j)
 if target==""{return stop("Для этой страницы нет подтверждённой серверной ссылки. Импортируйте сохранённую страницу рейтинга.")}
 u,e:=url.Parse(target);if e!=nil{return stop("Некорректный адрес рейтинга")}
 allowed,e:=robots.Allowed(u);if e!=nil||!allowed{return stop("robots.txt запрещает загрузку рейтинга")}
 if robots.CrawlDelay>30*time.Second{return stop("Crawl-delay превышает допустимую длительность шага. Используйте разрешённую выгрузку.")}
 if robots.CrawlDelay>0{timer:=time.NewTimer(robots.CrawlDelay);defer timer.Stop();select{case <-ctx.Done():return ctx.Err();case <-timer.C:}}
 b,status,h,e:=catalogFetch(ctx,c,target,768<<10)
 if e!=nil{return retry("LiveInternet: временная сетевая ошибка",h,5*time.Minute)}
 if status==429||status>=500&&status<=599{return retry(fmt.Sprintf("LiveInternet рейтинг: HTTP %d; автоматический импорт отложен",status),h,15*time.Minute)}
 if status!=200{return stop(fmt.Sprintf("LiveInternet рейтинг: HTTP %d; автоматический импорт остановлен",status))}
 sites,e:=parseCatalog(b);if e!=nil{return stop("LiveInternet не вернул распознаваемый рейтинг: "+e.Error()+". Загрузите сохранённую страницу.")}
 sum:=sha256.Sum256([]byte("liveinternet\n"+strings.Join(sites,"\n")));key:=hex.EncodeToString(sum[:])
 if j.Pages[key]{return stop("Рейтинг повторяет предыдущую страницу. Проверьте пагинацию или загрузите сохранённую страницу.")}
 before:=j.Found
 if e=importCatalogSites(ctx,s,&j,sites,"LiveInternet");e!=nil{return retry("Не удалось зарегистрировать пакет источников",nil,2*time.Minute)}
 if j.Found==before{return stop("На странице нет новых для этого задания источников. Пагинация остановлена.")}
 next:=catalogNextURL(j,b,target)
 j.Pages[key]=true;j.Page++;j.NextURL=next;j.RetryAt=time.Time{};j.Failures=0;j.Message=""
 if j.Found>=j.Limit||j.Page>2000{j.State="done";j.NextURL="";j.Message="Импорт завершён. Источники ожидают проверки."}else if next==""{j.State="needs_snapshot";j.Message="Первая доступная страница импортирована. Сервер не предоставил следующую ссылку; загрузите сохранённую страницу."}
 return saveCatalog(catalogDir,j)
}
