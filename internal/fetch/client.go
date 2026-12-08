package fetch

import (
 "context"
 "errors"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// Gate must atomically authorize and reserve each individual HTTP operation,
// including redirects, using current robots policy and origin/global budgets.
// A nil gate is rejected. Robots bootstrap requires its own narrowly scoped gate.
type Gate func(context.Context, *url.URL) error

type Client struct {
 http *http.Client
 gate Gate
}

type Result struct {
 URL string
 Status int
 Header http.Header
 Body []byte
}

type Resolver interface{LookupNetIP(context.Context,string,string)([]netip.Addr,error)}

func NewClient(blocked []netip.Prefix, gate Gate) (*Client,error) {
 return NewClientWithResolver(blocked,gate,net.DefaultResolver)
}

func NewClientWithResolver(blocked []netip.Prefix,gate Gate,resolver Resolver)(*Client,error){
 if resolver==nil{return nil,errors.New("explicit DNS resolver required")}
 if gate==nil{return nil,errors.New("fetch requires admission gate")}
 blocked=append([]netip.Prefix(nil),blocked...)
 for _,p:=range blocked{if !p.IsValid(){return nil,errors.New("invalid blocked prefix")}}
 dialer:= &net.Dialer{Timeout:5*time.Second}
 tr:= &http.Transport{
  Proxy:nil, DisableKeepAlives:true, DisableCompression:true,
  MaxResponseHeaderBytes:64<<10, TLSHandshakeTimeout:5*time.Second,
  ResponseHeaderTimeout:8*time.Second, MaxConnsPerHost:1,
  DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
   host,port,err:=net.SplitHostPort(address)
   if err!=nil || (port!="80" && port!="443"){return nil,errors.New("invalid destination")}
   var ips []netip.Addr
   if ip,e:=netip.ParseAddr(host);e==nil{ips=[]netip.Addr{ip}}else{
    ips,err=resolver.LookupNetIP(ctx,"ip",host)
    if err!=nil{return nil,err}
   }
   if !AllAnswersAllowed(ips,blocked){return nil,errors.New("destination denied")}
   // No DNS lookup after validation. Host and TLS SNI remain those of URL.
   return dialer.DialContext(ctx,"tcp",net.JoinHostPort(ips[0].Unmap().String(),port))
  },
 }
 return &Client{gate:gate,http:&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

// Get is bounded by one total deadline. It does not interpret HTML or publish
// content. Redirects require fresh gate approval; validators are URL-specific.
func(c *Client) Get(ctx context.Context, raw,etag,modified string)(Result,error){
 return c.GetKind(ctx,raw,etag,modified,Page)
}

// GetKind separates HTML and robots budgets. Sitemaps use a conservative bounded XML transport.
func(c *Client) GetKind(ctx context.Context, raw,etag,modified string,kind Kind)(Result,error){
 if kind!=Page&&kind!=Robots&&kind!=Sitemap{return Result{},errors.New("unsupported fetch kind")}
 if modified!=""||etag!=""&&(kind!=Page||!StrongETag(etag)){return Result{},errors.New("invalid conditional fetch")}
 ctx,cancel:=context.WithTimeout(ctx,15*time.Second);defer cancel()
 current,err:=registry.Normalize(raw);if err!=nil{return Result{},err}
 seen:=map[string]bool{}
 for hop:=0;hop<=5;hop++{
  if seen[current]{return Result{},errors.New("redirect loop")};seen[current]=true
  u,err:=url.Parse(current);if err!=nil{return Result{},err}
  if err=c.gate(ctx,u);err!=nil{return Result{},err}
  req,err:=http.NewRequestWithContext(ctx,http.MethodGet,current,nil);if err!=nil{return Result{},err}
  req.Header.Set("User-Agent","OLYBot/0.1")
  req.Header.Set("Accept-Encoding","gzip")
  if kind==Robots{req.Header.Set("Accept","text/plain")}else if kind==Sitemap{req.Header.Set("Accept","application/xml,text/xml,application/gzip,application/x-gzip")}else{req.Header.Set("Accept","text/html,application/xhtml+xml")}
  if hop==0 {
   if etag!=""{req.Header.Set("If-None-Match",etag)}
  }
  resp,err:=c.http.Do(req);if err!=nil{return Result{},err}
  if resp.StatusCode==301||resp.StatusCode==302||resp.StatusCode==303||resp.StatusCode==307||resp.StatusCode==308{
   target,e:=resp.Location();resp.Body.Close()
   if e!=nil{return Result{},e}
   if u.Scheme=="https"&&target.Scheme!="https"{return Result{},errors.New("HTTPS downgrade denied")}
   current,err=registry.Normalize(target.String());if err!=nil{return Result{},err};continue
  }
  result:=Result{URL:current,Status:resp.StatusCode,Header:resp.Header.Clone()}
  if resp.StatusCode!=200{resp.Body.Close();return result,nil}
  body,e:=readBounded(resp,kind);resp.Body.Close()
  if e!=nil{return Result{},e}
  result.Body=body;return result,nil
 }
 return Result{},errors.New("redirect limit exceeded")
}
