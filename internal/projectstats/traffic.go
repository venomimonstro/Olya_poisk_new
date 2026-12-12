// Package projectstats records bounded aggregate HTTP events, not people.
package projectstats

import (
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "net"
 "net/http"
 "net/url"
 "strings"
 "sync"
 "time"
)
type Row struct {
 Day string `json:"day"`
 Instance string `json:"instance"`
 Service string `json:"service"`
 Route string `json:"route"`
 Device string `json:"device"`
 Channel string `json:"channel"`
 Requests int64 `json:"requests"`
 Views int64 `json:"views"`
 Errors int64 `json:"errors"`
}
type Counter struct{mu sync.Mutex;instance,service string;rows map[[4]string]Row}
func New(service string)*Counter{
 var id [16]byte
 if _,e:=rand.Read(id[:]);e!=nil{return nil}
 return &Counter{instance:hex.EncodeToString(id[:]),service:service,rows:make(map[[4]string]Row)}
}
func route(r *http.Request,service string)string{
 if service=="chat"{if r.URL.Path=="/ai"&&(r.Method=="GET"||r.Method=="POST"){return "ai"};return ""}
 if r.Method!="GET"||len(r.URL.RawQuery)>4096{return ""}
 switch r.URL.Path{case "/":return "home";case "/search":if r.URL.Query().Get("type")=="products"{return "products"};return "search"
 case "/keystat":return "keystat";case "/maps":return "maps";case "/business":return "business";case "/help","/about","/privacy","/account":return "info"}
 return ""
}
func device(s string)string{
 s=strings.ToLower(s)
 if s==""{return "unknown"}
 for _,v:=range []string{"bot","spider","crawler","curl","python","wget","headless"}{if strings.Contains(s,v){return "bot"}}
 if strings.Contains(s,"mobile")||strings.Contains(s,"android")||strings.Contains(s,"iphone")||strings.Contains(s,"ipad"){return "mobile"}
 return "desktop"
}
func channel(raw,host string)string{
 if raw==""{return "direct"};if len(raw)>4096{return "referral"}
 u,e:=url.Parse(raw);if e!=nil||u.Hostname()==""{return "referral"}
 h:=strings.ToLower(u.Hostname());if h=="aionet.ru"||h==strings.ToLower(host)||h=="45.144.177.99"{return "internal"}
 for _,d:=range []string{"yandex.ru","ya.ru","google.com","google.ru","bing.com","mail.ru","duckduckgo.com"}{if h==d||strings.HasSuffix(h,"."+d){return "search"}}
 for _,d:=range []string{"vk.com","t.me","ok.ru","dzen.ru","facebook.com","instagram.com"}{if h==d||strings.HasSuffix(h,"."+d){return "social"}}
 return "referral"
}
type statusWriter struct{http.ResponseWriter;status int}
func(w *statusWriter)WriteHeader(n int){if w.status==0{w.status=n;w.ResponseWriter.WriteHeader(n)}}
func(w *statusWriter)Write(p []byte)(int,error){if w.status==0{w.WriteHeader(200)};return w.ResponseWriter.Write(p)}
func(w *statusWriter)Unwrap()http.ResponseWriter{return w.ResponseWriter}
func(c *Counter) Wrap(next http.Handler)http.Handler{
 if c==nil{return next}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 if r.URL.Path=="/internal/project-traffic"{
  host,_,e:=net.SplitHostPort(r.RemoteAddr)
  if e!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback()||r.Host!="127.0.0.1:8080"&&r.Host!="127.0.0.1:8092"||r.Method!="GET"||r.URL.RawQuery!=""||r.URL.ForceQuery||len(r.Header.Values("X-Aionet-Edge"))!=0{http.NotFound(w,r);return}
  c.mu.Lock();rows:=make([]Row,0,len(c.rows));for _,v:=range c.rows{rows=append(rows,v)};c.mu.Unlock()
  w.Header().Set("Cache-Control","no-store");w.Header().Set("Content-Type","application/json");_ = json.NewEncoder(w).Encode(rows);return
 }
 key:=route(r,c.service);if key==""{next.ServeHTTP(w,r);return}
 sw:=&statusWriter{ResponseWriter:w};next.ServeHTTP(sw,r)
 now:=time.Now().UTC();day:=now.Format("2006-01-02");yesterday:=now.AddDate(0,0,-1).Format("2006-01-02")
 d,ch:=device(r.UserAgent()),channel(r.Referer(),r.Host);k:=[4]string{day,key,d,ch}
 c.mu.Lock();defer c.mu.Unlock()
 for x:=range c.rows{if x[0]!=day&&x[0]!=yesterday{delete(c.rows,x)}}
 v:=c.rows[k];v.Day=day;v.Instance=c.instance;v.Service=c.service;v.Route=key;v.Device=d;v.Channel=ch;v.Requests++
 if r.Method=="GET"&&sw.status>=200&&sw.status<300{v.Views++}
 if sw.status>=400{v.Errors++};c.rows[k]=v
 })
}
