package websearch

import (
 "crypto/sha256"
 "crypto/rand"
 "crypto/subtle"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net"
 "net/http"
 "net/url"
 "strings"
 "sync/atomic"
 "time"
)
const edgeHeader="X-Aionet-Edge"
const betaMarker="beta-v1"
type Options struct{
 Beta bool
 Parallel int
 PortalOrigin,AIOrigin,ChatOrigin string
 StatsToken string
}
// Configure must be called before the listener serves requests.
func(h *Handler) Configure(o Options)error{
 if o.Parallel<1||o.Parallel>32||!validPortal(o.PortalOrigin)||!validPortal(o.AIOrigin)||!validChatOrigin(o.ChatOrigin)||o.StatsToken!=""&&(len(o.StatsToken)<32||len(o.StatsToken)>128){return errors.New("invalid web options")}
 var instance [16]byte;if _,e:=rand.Read(instance[:]);e!=nil{return errors.New("stats instance unavailable")}
 h.options=o;h.slots=make(chan struct{},o.Parallel);h.stats=&Stats{instance:hex.EncodeToString(instance[:])}
 h.statsHash=sha256.Sum256([]byte(o.StatsToken));h.statsEnabled=o.StatsToken!=""
 h.options.StatsToken=""
 return nil
}
func validPortal(s string)bool{
 if s==""{return true}
 u,e:=url.Parse(s);if e!=nil||u.Scheme!="https"||u.User!=nil||u.Port()!=""||u.Host==""||u.Host!=u.Hostname()||s!="https://"+u.Host||len(u.Host)>253||!strings.Contains(u.Host,".")||net.ParseIP(u.Host)!=nil{return false}
 for _,label:=range strings.Split(u.Host,"."){
  if len(label)<1||len(label)>63||label[0]=='-'||label[len(label)-1]=='-'{return false}
  for _,r:=range label{if !(r>='a'&&r<='z'||r>='0'&&r<='9'||r=='-'){return false}}
 }
 return true
}
// EdgeGate is applied to the whole mux. The marker is NOT authentication;
// the listener is private and only a reviewed TLS proxy sets this header.
// Default private profile refuses all traffic from the beta proxy.
func EdgeGate(next http.Handler,beta bool)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  values:=r.Header.Values(edgeHeader)
  if len(values)>0{
   if !beta||len(values)!=1||values[0]!=betaMarker{
    w.Header().Set("Cache-Control","no-store");http.Error(w,"Unavailable",503);return
   }
   switch r.URL.Path{
   case "/","/search","/ask","/help","/about","/privacy","/assets/search.css","/assets/maps.css","/assets/maps.js","/maps","/business","/wordstat","/keystat","/assets/project-analytics.js":
   default:w.Header().Set("Cache-Control","no-store");http.NotFound(w,r);return
   }
  }
  next.ServeHTTP(w,r)
 })
}
type Stats struct{
 instance string
 requests,success,empty,invalid,busy,unavailable atomic.Uint64
 latency [7]atomic.Uint64
}
var limitsMS=[6]int64{25,50,100,200,300,500}
func(s *Stats) Record(code int,empty bool,elapsed time.Duration){
 s.requests.Add(1)
 switch code{
 case 200:s.success.Add(1);if empty{s.empty.Add(1)}
 case 400:s.invalid.Add(1)
 case 429:s.busy.Add(1)
 default:s.unavailable.Add(1)
 }
 n:=elapsed.Milliseconds();i:=0;for i<len(limitsMS)&&n>limitsMS[i]{i++};s.latency[i].Add(1)
}
func(s *Stats) snapshot()map[string]any{
 bounds:=make([]string,0,7);counts:=make([]uint64,0,7)
 for _,v:=range limitsMS{bounds=append(bounds,time.Duration(v*int64(time.Millisecond)).String())}
 bounds=append(bounds,"over_500ms")
 for i:=range s.latency{counts=append(counts,s.latency[i].Load())}
 return map[string]any{"instance":s.instance,"requests":s.requests.Load(),"success":s.success.Load(),"empty":s.empty.Load(),"invalid":s.invalid.Load(),"busy":s.busy.Load(),"unavailable":s.unavailable.Load(),"latency_upper_bounds":bounds,"latency_non_cumulative_counts":counts,"scope":"process lifetime; GET /search only"}
}
func(h *Handler) StatsHandler()http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff")
  if !h.statsEnabled||r.URL.Path!="/internal/search-stats"||len(r.Header.Values(edgeHeader))!=0||r.Method!="GET"||r.URL.RawQuery!=""||r.URL.ForceQuery{http.NotFound(w,r);return}
  v:=r.Header.Values("Authorization")
  if len(v)!=1||!strings.HasPrefix(v[0],"Bearer ")||len(v[0])>135{w.WriteHeader(403);return}
  d:=sha256.Sum256([]byte(strings.TrimPrefix(v[0],"Bearer ")))
  if subtle.ConstantTimeCompare(d[:],h.statsHash[:])!=1{w.WriteHeader(403);return}
  w.Header().Set("Content-Type","application/json");snapshot:=h.stats.snapshot();if h.feedback!=nil{snapshot["feedback"]=h.feedback.Snapshot(time.Now())};_ = json.NewEncoder(w).Encode(snapshot)
 })
}
type trackedWriter struct{http.ResponseWriter;code int;empty bool}
func(w *trackedWriter)WriteHeader(code int){if w.code!=0{return};w.code=code;w.ResponseWriter.WriteHeader(code)}
func(w *trackedWriter)Write(b []byte)(int,error){if w.code==0{w.WriteHeader(200)};return w.ResponseWriter.Write(b)}
var cssVersion=func()string{h:=sha256.Sum256([]byte(css));return hex.EncodeToString(h[:])}()
var cssETag="\""+cssVersion+"\""
func serveCSS(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Content-Type","text/css; charset=utf-8")
 w.Header().Set("Cache-Control","public, max-age=3600")
 w.Header().Set("ETag",cssETag)
 if r.Header.Get("If-None-Match")==cssETag{w.WriteHeader(304);return}
 if r.Method=="HEAD"{return}
 _,_=w.Write([]byte(css))
}

// Only an operator-configured HTTPS origin, never a request Host header.
func validChatOrigin(s string)bool{
 if validPortal(s){return true};u,e:=url.Parse(s);if e!=nil||u.Scheme!="https"||u.User!=nil||s!="https://"+u.Host||u.Port()!=""{return false};ip:=net.ParseIP(u.Host);return ip!=nil&&ip.To4()!=nil&&ip.String()==u.Host&&ip.IsGlobalUnicast()&&!ip.IsPrivate()
}
