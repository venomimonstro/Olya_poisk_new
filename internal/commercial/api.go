package commercial

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/business"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
type Authorizer interface{
 Reserve(context.Context,Key,string)(Grant,error)
 Confirm(context.Context,Key,string,Grant)error
}
type SiteSearch interface{SearchOrigin(context.Context,string,string)([]search.Hit,error)}
type BusinessSearch interface{Search(context.Context,business.Filter)([]business.Result,error)}
type Handler struct{access Authorizer;site SiteSearch;business BusinessSearch;slots chan struct{};growthOrigin string}
func NewHandler(a Authorizer,s SiteSearch,b BusinessSearch,n int)(*Handler,error){
 if a==nil||s==nil||b==nil||n<1||n>16{return nil,ErrDenied}
 return &Handler{access:a,site:s,business:b,slots:make(chan struct{},n)},nil
}
func (h *Handler) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff")
 if r.URL.Path=="/growth"{h.serveGrowth(w,r);return}
 if r.Method!="POST"{w.WriteHeader(405);return}
 product:=""
 switch r.URL.Path{case "/v1/site-search":product="site_search";case "/v1/business-search":product="business_search";default:w.WriteHeader(404);return}
 if r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(400);return}
 headers:=r.Header.Values("Authorization")
 if len(headers)!=1||!strings.HasPrefix(headers[0],"Bearer "){w.WriteHeader(401);return}
 key,e:=Parse(strings.TrimPrefix(headers[0],"Bearer "));if e!=nil{w.WriteHeader(401);return}
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if e!=nil||media!="application/json"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 r.Body=http.MaxBytesReader(w,r.Body,4096);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 var q struct{Query string `json:"query"`}
 var f business.Filter;var extra any
 if product=="site_search"{
  if d.Decode(&q)!=nil||d.Decode(&extra)!=io.EOF{w.WriteHeader(400);return}
  if _,e=search.Parse(q.Query);e!=nil{w.WriteHeader(400);return}
 }else{
  if d.Decode(&f)!=nil||d.Decode(&extra)!=io.EOF||!f.Valid(){w.WriteHeader(400);return}
 }
 ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
 grant,e:=h.access.Reserve(ctx,key,product);if e!=nil{status(w,e);return}
 if grant.Product!=product||grant.Project==""||product=="site_search"&&grant.Origin==""{w.WriteHeader(403);return}
 var out any
 if product=="site_search"{
  hits,err:=h.site.SearchOrigin(ctx,q.Query,grant.Origin);if err!=nil{status(w,err);return}
  type item struct{URL string `json:"url"`;Title string `json:"title"`;Snippet string `json:"snippet"`}
  result:=make([]item,0,len(hits));for _,hit:=range hits{result=append(result,item{hit.URL,hit.Title,hit.Snippet})};out=result
 }else{
  rows,err:=h.business.Search(ctx,f);if err!=nil{status(w,err);return};out=rows
 }
 if e=h.access.Confirm(ctx,key,product,grant);e!=nil{status(w,e);return}
 if ctx.Err()!=nil{w.WriteHeader(503);return}
 raw,e:=json.Marshal(map[string]any{"results":out});if e!=nil||len(raw)>1<<20{w.WriteHeader(503);return}
 w.Header().Set("Content-Type","application/json; charset=utf-8");w.Write(raw)
}
func status(w http.ResponseWriter,e error){
 switch{case errors.Is(e,ErrDenied):w.WriteHeader(403)
 case errors.Is(e,ErrQuota),errors.Is(e,search.ErrBusy):w.WriteHeader(429)
 case errors.Is(e,search.ErrQuery),errors.Is(e,business.ErrInvalid):w.WriteHeader(400)
 default:w.WriteHeader(503)}
}
