package crawlrun

import (
 "context"
 "net/http"
 "strconv"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

// RobotsCache belongs to the trusted coordinator, never the network agent.
// A hit must atomically validate the current lease and mark its logical
// robots prerequisite, without consuming an HTTP permit.
type RobotsCache interface{
 LoadRobots(context.Context,Lease)(fetch.Result,bool,error)
 SaveRobots(context.Context,Lease,fetch.Result,time.Duration)error
}

func cacheLifetime(r fetch.Result)time.Duration{
 var ttl time.Duration
 switch r.Status{
 case 200:ttl=15*time.Minute
 case 404,410:ttl=5*time.Minute
 default:return 0
 }
 if len(r.Body)>16384{return 0}
 for _,v:=range r.Header.Values("Cache-Control"){
  for _,part:=range strings.Split(v,","){
   key,value,_:=strings.Cut(strings.ToLower(strings.TrimSpace(part)),"=")
   switch strings.TrimSpace(key){
   case "no-store","no-cache","private":return 0
   case "max-age","s-maxage":
    n,e:=strconv.ParseInt(strings.Trim(strings.TrimSpace(value),"\""),10,32)
    if e!=nil||n<=0{return 0}
    if d:=time.Duration(n)*time.Second;d<ttl{ttl=d}
   }
  }
 }
 if strings.EqualFold(strings.TrimSpace(r.Header.Get("Pragma")),"no-cache"){return 0}
 // Age is subtracted conservatively; malformed age means no reuse.
 if age:=r.Header.Get("Age");age!=""{
  n,e:=strconv.ParseInt(strings.TrimSpace(age),10,32);if e!=nil||n<0{return 0}
  ttl-=time.Duration(n)*time.Second
 }
 if expires:=r.Header.Get("Expires");expires!=""{
  t,e:=http.ParseTime(expires);if e!=nil{return 0}
  if d:=time.Until(t);d<ttl{ttl=d}
 }
 if ttl<=0{return 0};return ttl
}
