package workspaceweb

import("context";"encoding/json";"errors";"github.com/venomimonstro/Olya_poisk_new/internal/strictjson";"mime";"net/http";"net/url";"strings";"time";"github.com/venomimonstro/Olya_poisk_new/internal/webmaster";"github.com/venomimonstro/Olya_poisk_new/internal/identity")
type SyncReceiver interface{ReceiveSync(context.Context,string,string,string,string,string,[]string)(webmaster.SyncResult,error)}
type syncNative struct{Origin string `json:"origin"`;Event string `json:"event_id"`;Action string `json:"action"`;URLs []string `json:"urls"`}
type syncIndexNow struct{Host string `json:"host"`;Key string `json:"key"`;KeyLocation string `json:"keyLocation"`;URLs []string `json:"urlList"`}
func WrapSync(next http.Handler,s SyncReceiver,enabled bool)http.Handler{
 slots:=make(chan struct{},2)
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/sync/v1/events"&&r.URL.Path!="/indexnow"{next.ServeHTTP(w,r);return}
  w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer")
  if !enabled||s==nil{w.WriteHeader(404);return}
  if len(r.Header.Values("Cookie"))!=0||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(400);return}
  select{case slots<-struct{}{}:defer func(){<-slots}();default:w.WriteHeader(429);return}
  ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
  var scope,key,event,action,protocol string;var urls []string
  if r.URL.Path=="/sync/v1/events"{
   if r.Method!="POST"{w.WriteHeader(405);return}
   auth:=r.Header.Values("Authorization");if len(auth)!=1||!strings.HasPrefix(auth[0],"Bearer ")||len(auth[0])!=71{w.WriteHeader(403);return}
   var v syncNative;if !decodeSync(w,r,&v){return}
   scope,key,event,action,protocol,urls=v.Origin,strings.TrimPrefix(auth[0],"Bearer "),v.Event,v.Action,"native",v.URLs
  }else{
   protocol="indexnow";action="update"
   if len(r.Header.Values("Authorization"))!=0{w.WriteHeader(400);return}
   var v syncIndexNow
   switch r.Method{
   case "POST":if !decodeSync(w,r,&v){return}
   case "GET":
    if len(r.URL.RawQuery)>2048{w.WriteHeader(400);return}
    q,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil||len(q)<2||len(q)>3||len(q["url"])!=1||len(q["key"])!=1||len(q["keyLocation"])>1||len(q)==3&&len(q["keyLocation"])!=1{w.WriteHeader(400);return}
    u,e:=url.Parse(q.Get("url"));if e!=nil||u.Scheme!="https"{w.WriteHeader(422);return}
    v=syncIndexNow{Host:u.Host,Key:q.Get("key"),KeyLocation:q.Get("keyLocation"),URLs:[]string{q.Get("url")}}
   default:w.WriteHeader(405);return
   }
   scope="https://"+v.Host;sc,e:=webmaster.ParseScope(scope);if e!=nil||sc.Origin!=scope||sc.Host!=v.Host{w.WriteHeader(422);return}
   // Registered key only. Never fetch user-supplied keyLocation. Non-root
   // delegation is not part of this local compatibility profile.
   if v.KeyLocation!=""&&v.KeyLocation!=scope+"/"+v.Key+".txt"{w.WriteHeader(422);return}
   key,urls=v.Key,v.URLs;event,e=identity.RandomUUID();if e!=nil{w.WriteHeader(503);return}
  }
  result,e:=s.ReceiveSync(ctx,scope,protocol,key,event,action,urls)
  if e!=nil{if errors.Is(e,webmaster.ErrProof){w.WriteHeader(422)}else{w.WriteHeader(503)};return}
  code:=200;switch result.Status{case "ok":case "denied":code=403;case "invalid":code=422;case "quota","capacity":code=429;case "conflict":code=409;default:code=503}
  if code==429{w.Header().Set("Retry-After","3600")}
  if protocol=="indexnow"{w.WriteHeader(code);return}
  w.Header().Set("Content-Type","application/json");w.WriteHeader(code);_ =json.NewEncoder(w).Encode(result)
 })
}
func decodeSync(w http.ResponseWriter,r *http.Request,v any)bool{
 if r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(400);return false}
 media,params,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if len(r.Header.Values("Content-Type"))!=1||e!=nil||media!="application/json"||params["charset"]!=""&&!strings.EqualFold(params["charset"],"utf-8"){w.WriteHeader(415);return false}
 r.Body=http.MaxBytesReader(w,r.Body,32<<10)
 if strictjson.ReadObject(r.Body,32<<10,v)!=nil{w.WriteHeader(400);return false};return true
}
