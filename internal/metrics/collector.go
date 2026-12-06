package metrics

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"
)

var idRE=regexp.MustCompile(`^[a-f0-9]{32}$`)
var keyRE=regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
var ErrRejected=errors.New("event rejected")
var ErrQuota=errors.New("event quota exhausted")

type Event struct {
 Counter string `json:"counter"`
 ID string `json:"id"`
 Kind string `json:"kind"`
 Key string `json:"key"`
}
func valid(e Event)bool{
 return idRE.MatchString(e.Counter)&&idRE.MatchString(e.ID)&&keyRE.MatchString(e.Key)&&(e.Kind=="pageview"||e.Kind=="goal")
}
func validOrigin(raw string)bool{
 u,e:=url.Parse(raw)
 return e==nil&&u.Scheme=="https"&&u.User==nil&&u.Hostname()!=""&&u.Port()==""&&u.Path==""&&u.RawQuery==""&&!u.ForceQuery&&u.Fragment==""&&raw=="https://"+strings.ToLower(u.Host)&&!strings.ContainsAny(raw," \t\r\n")&&len(raw)<=512
}
// Store must authorize the exact origin, counter, property and registered key,
// deduplicate and apply quotas atomically. An Origin header is not proof of a human visit.
type Store interface{Collect(context.Context,string,Event)error}
type Handler struct{store Store;slots chan struct{}}
func NewHandler(s Store,parallel int)(*Handler,error){
 if s==nil||parallel<1||parallel>32{return nil,ErrRejected}
 return &Handler{s,make(chan struct{},parallel)},nil
}
func(h *Handler)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 if r.URL.Path=="/counter.js"&&r.Method==http.MethodGet&&r.URL.RawQuery==""&&!r.URL.ForceQuery{
  w.Header().Set("Content-Type","application/javascript; charset=utf-8");w.Write(counterScript);return
 }
 if r.URL.Path!="/v1/events"||r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(404);return}
 if r.Method!=http.MethodPost{w.Header().Set("Allow","POST");w.WriteHeader(405);return}
 origin:=r.Header.Get("Origin")
 if len(r.Header.Values("Origin"))!=1||!validOrigin(origin){w.WriteHeader(403);return}
 w.Header().Set("Access-Control-Allow-Origin",origin)
 w.Header().Set("Vary","Origin")
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if e!=nil||media!="text/plain"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 r.Body=http.MaxBytesReader(w,r.Body,1024)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 var event Event;var extra any
 if d.Decode(&event)!=nil||d.Decode(&extra)!=io.EOF||!valid(event){w.WriteHeader(400);return}
 ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second);defer cancel()
 switch e:=h.store.Collect(ctx,origin,event);{
 case e==nil:w.WriteHeader(204)
 case errors.Is(e,ErrRejected):w.WriteHeader(403)
 case errors.Is(e,ErrQuota):w.WriteHeader(429)
 default:w.WriteHeader(503)
 }
}
