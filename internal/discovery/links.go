// Package discovery selects conservative same-origin candidates. It does
// not authorize network requests or grant indexing permission.
package discovery

import (
 "crypto/sha256"
 "net/url"
 "path"
 "sort"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const PerDocument=4
const MaxInput=256
type candidate struct{url string; priority int; score [32]byte}

func Select(source string,links []string)[]string{return SelectAdaptive(source,links,nil,nil)}

// Eligible exposes normalized same-origin candidates before selection; no network permission is implied.
func Eligible(source string,links []string)[]string{
 if len(links)>MaxInput{return nil};out:=make([]string,0,len(links));seen:=map[string]bool{}
 for _,raw:=range links{v:=PageCandidate(source,raw);if v!=""&&!seen[v]{out=append(out,v);seen[v]=true}}
 return out
}
func SelectAdaptive(source string,links []string,known map[string]bool,hints RouteHints)[]string{
 n,e:=registry.Normalize(source);if e!=nil||n!=source||len(links)>MaxInput{return nil}
 base,e:=url.Parse(n);if e!=nil{return nil}
 seen:=map[string]bool{}
 choices:=make([]candidate,0,len(links))
 for _,raw:=range links{
  v,e:=registry.Normalize(raw);if e!=nil||v==source||seen[v]||known[v]{continue}
  u,e:=url.Parse(v);if e!=nil||u.Scheme!=base.Scheme||u.Host!=base.Host||!plausible(u){continue}
  seen[v]=true
  choices=append(choices,candidate{v,ContentPriority(u)+hints.Adjustment(v),sha256.Sum256([]byte(source+"\x00"+v))})
 }
 sort.Slice(choices,func(i,j int)bool{if choices[i].priority!=choices[j].priority{return choices[i].priority>choices[j].priority};return string(choices[i].score[:])<string(choices[j].score[:])})
 if len(choices)>PerDocument{
  // Retain one deterministic exploration slot, so unknown routes are not starved.
  best:=PerDocument-1;for i:=PerDocument;i<len(choices);i++{if (choices[i].priority>=0||hints.Adjustment(choices[i].url)<0)&&string(choices[i].score[:])<string(choices[best].score[:]){best=i}}
  // The home page may spend one exploration slot on an actual contact route.
  if base.Path==""||base.Path=="/"{for i:=PerDocument-1;i<len(choices);i++{if u,e:=url.Parse(choices[i].url);e==nil&&isContactRoute(u.Path){best=i;break}}}
  choices[PerDocument-1]=choices[best];choices=choices[:PerDocument]
 }
 out:=make([]string,0,len(choices));for _,c:=range choices{out=append(out,c.url)};return hints.LimitNoise(out)
}
func plausible(u *url.URL)bool{
 // Conservative automatic expansion only. Explicit operator seeds may
 // retain useful query parameters; this path avoids automatic facet traps.
 if u.RawQuery!=""||u.ForceQuery||len(u.EscapedPath())>512||strings.Count(u.Path,"/")>6{return false}
 p:=strings.ToLower(u.Path)
 if trapPath(u,p){return false}
 if p=="/robots.txt"||strings.HasPrefix(p,"/.well-known/"){return false}
 for _,segment:=range strings.Split(strings.Trim(p,"/"),"/"){
  switch segment{case "password-reset","reset-password","forgot-password","recover-password","add-to-cart","remove-from-cart","order-status","checkout-success","checkout-failure","email-confirmation","confirm-email","oauth2","sign-in","sign-out","восстановление-пароля","сброс-пароля","подтверждение-почты","корзина","личный-кабинет","личный_кабинет","вход","регистрация","фильтр","сортировка","filter","filters","sort","sorting","facet","facets","personal","basket","sessionid","tags","tag","authors","author","archives","archive","print-version","printversion","amp","admin","wp-admin","wp-login.php","login","logout","register","cart","checkout","account","search","calendar","api","wp-json","xmlrpc.php","wp-content","wp-includes","ajax","auth","oauth","session","captcha","rss","feed","feeds","compare","wishlist","subscribe","unsubscribe","print","rss.xml","robots.txt","sitemap.xml":return false}
 }
 switch path.Ext(p){case ".jpg",".jpeg",".png",".gif",".webp",".svg",".ico",".css",".js",".zip",".gz",".tar",".pdf",".mp4",".mp3",".woff",".woff2",".xml",".yml",".exe",".json",".csv",".txt",".rss",".atom",".map",".webmanifest",".ttf",".otf",".eot",".avif",".bmp",".tiff",".webm",".avi",".mov",".wav",".ogg",".rar",".7z",".apk",".doc",".docx",".xls",".xlsx",".ppt",".pptx",".sql",".bak",".log":return false}
 return true
}

// PageCandidate shares the same conservative automatic discovery policy with
// sitemap sampling. It never authorizes a fetch.
func PageCandidate(source,raw string)string{
 n,e:=registry.Normalize(raw);if e!=nil||n==source{return ""}
 base,e:=url.Parse(source);if e!=nil{return ""};u,e:=url.Parse(n)
 if e!=nil||u.Scheme!=base.Scheme||u.Host!=base.Host||!plausible(u){return ""};return n
}

// ContentPriority is a weak URL-only discovery signal, not a publication
// policy or a topic classifier. Preserve unknown routes for exploration.
func ContentPriority(u *url.URL)int{
 if u==nil{return 0}
 parts:=strings.Split(strings.Trim(strings.ToLower(u.Path),"/"),"/")
 score:=0
 for _,seg:=range parts{
  switch seg{
  case "kvartiry","kvartira","apartments","apartment","realty","real-estate","nedvizhimost","novostroyki","flats","cars","auto","avto","catalog","models","model","brands","marki","marka","products","product","services","uslugi","articles","article","reviews","review","obzory","encyclopedia","wiki":score+=3
  case "news","novosti","blog":score++
  case "tag","tags","author","authors","archive","archives","page","pages","category":score-=3
  case "about","contacts","contact","privacy","terms","policy","agreement","delivery","payment","help","faq","politika-konfidencialnosti","politika-konfidentsialnosti","privacy-policy","terms-of-use","cookie-policy","политика-конфиденциальности","пользовательское-соглашение","условия-использования","presskit","press-kit","gallery","galereya","галерея":score-=5
  }
  if strings.Contains(seg,"-")&&len(seg)>=8{score+=2}
 }
 if len(parts)>1{score++}
 if score>12{return 12};if score< -12{return -12};return score
}

func isContactRoute(raw string)bool{
 for _,part:=range strings.Split(strings.ToLower(raw),"/"){switch part{case "contact","contacts","contact-us","kontakty","kontakti","контакты","адреса","addresses":return true}}
 return false
}

// QueuePriority is deliberately below explicit high-priority operator seeds.
// Contacts are useful for geo profiles but are not general crawl expansion hubs.
func QueuePriority(raw string)int{
 u,e:=url.Parse(raw);if e!=nil{return 100}
 if isContactRoute(u.Path){return 120}
 v:=100+ContentPriority(u)*12
 if v<20{return 20};if v>240{return 240};return v
}
