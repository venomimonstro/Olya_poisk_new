// Package fetchrpc transports bounded HTTP fetches over a private Unix socket.
// The fetch agent has no database credentials. Only the trusted data service
// may use this socket. A compromised fetch agent can still falsify observations;
// the transport authenticates the peer, not the truth of internet content.
package fetchrpc

import (
 "github.com/venomimonstro/Olya_poisk_new/internal/strictjson"
 "bytes"
 "context"
 "crypto/subtle"
 "encoding/json"
 "errors"
 "io"
 "log"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "path/filepath"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const maxRequest=8192
const maxResponse=3<<20
// The trusted crawler supports up to eight simultaneous leases.
const remoteConnections=16
var ErrRPC=errors.New("private fetch RPC rejected or unavailable")
// ErrOriginFetch is a completed fetch-agent failure, not a transport or authorization failure.
var ErrOriginFetch=fetch.ErrOriginUnavailable

type request struct{URL string;Kind fetch.Kind;ETag string `json:"etag,omitempty"`}
type Remote struct{token string;http *http.Client}
func NewRemote(socket,token string)(*Remote,error){
 if !filepath.IsAbs(socket)||len(socket)>100||len(token)<43||len(token)>128||strings.ContainsAny(token," \t\r\n"){return nil,ErrRPC}
 tr:=&http.Transport{Proxy:nil,DisableCompression:true,MaxIdleConns:remoteConnections,MaxConnsPerHost:remoteConnections,MaxIdleConnsPerHost:remoteConnections,IdleConnTimeout:30*time.Second,MaxResponseHeaderBytes:8192,
 DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return (&net.Dialer{Timeout:time.Second}).DialContext(ctx,"unix",socket)}}
 return &Remote{token,&http.Client{Transport:tr,Timeout:17*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func valid(q request)bool{
 if q.ETag!=""&&(q.Kind!=fetch.Page||!fetch.StrongETag(q.ETag)){return false}
 n,e:=registry.Normalize(q.URL);if e!=nil||n!=q.URL{return false}
 u,e:=url.Parse(n);if e!=nil{return false}
 if q.Kind==fetch.Robots{return u.EscapedPath()=="/robots.txt"&&u.RawQuery==""&&!u.ForceQuery}
 return (q.Kind==fetch.Page||q.Kind==fetch.Sitemap)&&u.EscapedPath()!="/robots.txt"
}
func (r *Remote) Fetch(ctx context.Context,raw string,kind fetch.Kind)(fetch.Result,error){
 return r.fetch(ctx,request{URL:raw,Kind:kind})
}
func(r *Remote) FetchConditional(ctx context.Context,raw,etag string)(fetch.Result,error){
 if !fetch.StrongETag(etag){return fetch.Result{},ErrRPC}
 return r.fetch(ctx,request{URL:raw,Kind:fetch.Page,ETag:etag})
}
func(r *Remote) fetch(ctx context.Context,q request)(fetch.Result,error){
 if !valid(q){return fetch.Result{},ErrRPC}
 b,e:=json.Marshal(q);if e!=nil{return fetch.Result{},e}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,"http://oly-fetch/v1/fetch",bytes.NewReader(b));if e!=nil{return fetch.Result{},e}
 req.Header.Set("Authorization","Bearer "+r.token);req.Header.Set("Content-Type","application/json")
 resp,e:=r.http.Do(req);if e!=nil{return fetch.Result{},ErrRPC};defer resp.Body.Close()
 if resp.StatusCode==http.StatusBadGateway{return fetch.Result{},errors.Join(ErrRPC,ErrOriginFetch)}
 if resp.StatusCode!=200{return fetch.Result{},ErrRPC}
 b,e=io.ReadAll(io.LimitReader(resp.Body,maxResponse+1));if e!=nil||len(b)>maxResponse{return fetch.Result{},ErrRPC}
 var out fetch.Result
 if e=strictjson.DecodeObject(b,&out);e!=nil||!validResult(q,out){return fetch.Result{},ErrRPC}
 return out,nil
}
func validResult(q request,r fetch.Result)bool{
 limit:=fetch.MaxHTML;if q.Kind==fetch.Robots{limit=fetch.MaxRobots}else if q.Kind==fetch.Sitemap{limit=fetch.MaxSitemap}
 if r.URL!=q.URL||r.Status<100||r.Status>599||len(r.Body)>limit||r.Status!=200&&len(r.Body)>0{return false}
 total:=0
 for k,vs:=range r.Header{
  if k!="Content-Type"&&k!="X-Robots-Tag"&&k!="Retry-After"&&k!="Cache-Control"&&k!="Age"&&k!="Expires"&&k!="Pragma"&&k!="Etag"&&k!="Vary"&&k!="Last-Modified"&&k!="Date"{return false}
  for _,v:=range vs{total+=len(v);if total>8192||strings.ContainsAny(v,"\r\n\x00"){return false}}
 }
 return true
}
type execute func(context.Context,request)(fetch.Result,error)
type handler struct{token string;execute execute;slots chan struct{}}
func NewHandler(token string,blocked []netip.Prefix,parallel int)(http.Handler,error){
 return NewHandlerWithResolver(token,blocked,parallel,net.DefaultResolver)
}
func NewHandlerWithResolver(token string,blocked []netip.Prefix,parallel int,resolver fetch.Resolver)(http.Handler,error){
 return NewHandlerWithTransport(token,blocked,parallel,resolver,false)
}
func NewHandlerWithTransport(token string,blocked []netip.Prefix,parallel int,resolver fetch.Resolver,reuse bool)(http.Handler,error){
 if resolver==nil{return nil,ErrRPC}
 if len(token)<43||len(token)>128||strings.ContainsAny(token," \t\r\n")||parallel<1||parallel>16{return nil,ErrRPC}
 blocked=append([]netip.Prefix(nil),blocked...)
 for _,p:=range blocked{if !p.IsValid(){return nil,ErrRPC}}
 var pool *fetch.Pool
 if reuse{var e error;pool,e=fetch.NewPool(blocked,resolver,parallel);if e!=nil{return nil,e}}
 run:=func(ctx context.Context,q request)(fetch.Result,error){
  if pool!=nil{return pool.Get(ctx,q.URL,q.ETag,q.Kind,func(_ context.Context,u *url.URL)error{if u==nil||u.String()!=q.URL{return ErrRPC};return nil})}
  c,e:=fetch.NewClientWithResolver(blocked,func(_ context.Context,u *url.URL)error{
   if u==nil||u.String()!=q.URL{return ErrRPC};return nil
  },resolver);if e!=nil{return fetch.Result{},e}
  return c.GetKind(ctx,q.URL,q.ETag,"",q.Kind)
 }
 return &handler{token,run,make(chan struct{},parallel)},nil
}
func(h *handler)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if r.Method!=http.MethodPost||r.URL.Path!="/v1/fetch"||r.URL.RawQuery!=""||r.URL.ForceQuery||r.URL.IsAbs()||r.Host!="oly-fetch"{http.NotFound(w,r);return}
 if len(r.Header.Values("Authorization"))!=1||subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")),[]byte("Bearer "+h.token))!=1{w.WriteHeader(401);return}
 if len(r.Header.Values("Content-Type"))!=1||r.Header.Get("Content-Type")!="application/json"||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(415);return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 r.Body=http.MaxBytesReader(w,r.Body,maxRequest)
 var q request
 if strictjson.ReadObject(r.Body,maxRequest,&q)!=nil||!valid(q){w.WriteHeader(400);return}
 ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
 out,e:=h.execute(ctx,q);if e!=nil||ctx.Err()!=nil{if e==nil{e=ctx.Err()};log.Printf("fetch kind=%d failure=%s",q.Kind,failureClass(e));w.WriteHeader(502);return}
 headers:=make(http.Header)
 for _,k:=range []string{"Content-Type","X-Robots-Tag","Retry-After","Cache-Control","Age","Expires","Pragma","Etag","Vary","Last-Modified","Date"}{for _,v:=range out.Header.Values(k){headers.Add(k,v)}}
 out.Header=headers
 if !validResult(q,out){w.WriteHeader(502);return}
 b,e:=json.Marshal(out);if e!=nil||len(b)>maxResponse{w.WriteHeader(502);return}
 w.Header().Set("Content-Type","application/json");w.Write(b)
}
