package fetch

import (
 "bufio"
 "context"
 "crypto/tls"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "sync"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// Pool implements exactly one HTTP/1.1 exchange per permit, without
// net/http.Transport's implicit retries, HTTP/2 coalescing or redirects.
// It is used exclusively by the private fetch agent. DNS is checked even
// for reuse. Active requests are bounded independently by RPC admission.
type Pool struct {
 resolver Resolver
 blocked []netip.Prefix
 dial func(context.Context,string,string)(net.Conn,error)
 mu sync.Mutex
 idle map[poolKey]*pooled
 maxIdle int
 closed bool
}
type poolKey struct{scheme,host,ip string}
type headerReader struct{r io.Reader;remaining int64}
func(h *headerReader) Read(b []byte)(int,error){
 if h.remaining<0{return h.r.Read(b)}
 if h.remaining==0{return 0,errors.New("HTTP header budget")}
 if int64(len(b))>h.remaining{b=b[:h.remaining]}
 n,e:=h.r.Read(b);h.remaining-=int64(n);return n,e
}
type pooled struct{
 conn net.Conn
 hr *headerReader
 reader *bufio.Reader
 until time.Time
 uses int
 timer *time.Timer
}
const poolTTL=25*time.Second
func NewPool(blocked []netip.Prefix,resolver Resolver,maxIdle int)(*Pool,error){
 if resolver==nil||maxIdle<1||maxIdle>24{return nil,errors.New("invalid pool config")}
 for _,v:=range blocked{if !v.IsValid(){return nil,errors.New("invalid blocked prefix")}}
 return &Pool{resolver:resolver,blocked:append([]netip.Prefix(nil),blocked...),dial:(&net.Dialer{Timeout:5*time.Second}).DialContext,idle:make(map[poolKey]*pooled),maxIdle:maxIdle},nil
}
func(p *Pool) prune(now time.Time){
 for k,c:=range p.idle{if !now.Before(c.until){if c.timer!=nil{c.timer.Stop()};c.conn.Close();delete(p.idle,k)}}
}
func(p *Pool) Close(){
 p.mu.Lock();defer p.mu.Unlock();p.closed=true
 for k,c:=range p.idle{if c.timer!=nil{c.timer.Stop()};c.conn.Close();delete(p.idle,k)}
}
func(p *Pool) take(k poolKey)(*pooled,error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.closed{return nil,errors.New("pool closed")}
 p.prune(time.Now())
 // Remove idle sockets for the same origin that no longer match DNS.
 for key,c:=range p.idle{if key.scheme==k.scheme&&key.host==k.host&&key!=k{if c.timer!=nil{c.timer.Stop()};c.conn.Close();delete(p.idle,key)}}
 c:=p.idle[k];delete(p.idle,k);if c!=nil&&c.timer!=nil{c.timer.Stop()};return c,nil
}
func(p *Pool) put(k poolKey,c *pooled){
 p.mu.Lock();defer p.mu.Unlock()
 p.prune(time.Now())
 if p.closed||c.uses>=8||!time.Now().Before(c.until)||len(p.idle)>=p.maxIdle||p.idle[k]!=nil{c.conn.Close();return}
 p.idle[k]=c
 c.timer=time.AfterFunc(time.Until(c.until),func(){
  p.mu.Lock();defer p.mu.Unlock()
  if p.idle[k]==c&&!time.Now().Before(c.until){delete(p.idle,k);c.conn.Close()}
 })
}
func(p *Pool) open(ctx context.Context,k poolKey,port string)(*pooled,error){
 c,e:=p.dial(ctx,"tcp",net.JoinHostPort(k.ip,port));if e!=nil{return nil,e}
 if d,ok:=ctx.Deadline();ok{if e=c.SetDeadline(d);e!=nil{c.Close();return nil,e}}
 if k.scheme=="https"{
  t:=tls.Client(c,&tls.Config{ServerName:k.host,MinVersion:tls.VersionTLS12,NextProtos:[]string{"http/1.1"}})
  if e=t.HandshakeContext(ctx);e!=nil{c.Close();return nil,e};c=t
 }
 h:=&headerReader{r:c,remaining:-1}
 return &pooled{conn:c,hr:h,reader:bufio.NewReaderSize(h,4096),until:time.Now().Add(poolTTL)},nil
}
// Get performs one exact URL request. A stale idle socket costs the already
// reserved permit and returns an error; no retry or alternate address.
func(p *Pool) Get(ctx context.Context,raw,etag string,kind Kind,gate Gate)(Result,error){
 if gate==nil||kind!=Page&&kind!=Robots&&kind!=Sitemap||etag!=""&&(kind!=Page||!StrongETag(etag)){return Result{},errors.New("invalid pooled request")}
 ctx,cancel:=context.WithTimeout(ctx,15*time.Second);defer cancel()
 n,e:=registry.Normalize(raw);if e!=nil||n!=raw{return Result{},errors.New("invalid exact URL")}
 u,e:=url.Parse(n);if e!=nil{return Result{},e}
 if e=gate(ctx,u);e!=nil{return Result{},e}
 host:=u.Hostname();port:="80";if u.Scheme=="https"{port="443"}
 var ips []netip.Addr
 if ip,err:=netip.ParseAddr(host);err==nil{ips=[]netip.Addr{ip}}else{ips,e=p.resolver.LookupNetIP(ctx,"ip",host);if e!=nil{return Result{},e}}
 if !AllAnswersAllowed(ips,p.blocked){return Result{},errors.New("destination denied")}
 k:=poolKey{u.Scheme,host,ips[0].Unmap().String()}
 c,e:=p.take(k);if e!=nil{return Result{},e}
 if c==nil{c,e=p.open(ctx,k,port);if e!=nil{return Result{},e}}
 reuse:=false
 defer func(){if reuse{p.put(k,c)}else{c.conn.Close()}}()
 c.uses++
 deadline,_:=ctx.Deadline();if e=c.conn.SetDeadline(deadline);e!=nil{return Result{},e}
 // Cancellation must not race a subsequent borrower. If the callback
 // started, this socket is never returned to the pool.
 stop:=context.AfterFunc(ctx,func(){c.conn.Close()})
 defer stop()
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,n,nil);if e!=nil{return Result{},e}
 req.Header.Set("User-Agent","OLYBot/0.1")
 req.Header.Set("Accept-Encoding","gzip")
 req.Header.Set("Accept",acceptFor(kind))
 if etag!=""{req.Header.Set("If-None-Match",etag)}
 if e=req.Write(c.conn);e!=nil{return Result{},e}
 c.hr.remaining=64<<10
 resp,e:=http.ReadResponse(c.reader,req)
 c.hr.remaining=-1
 if e!=nil{return Result{},e}
 // On error close the socket before Body.Close (which may drain data).
 defer func(){if !reuse{c.conn.Close()};resp.Body.Close()}()
 if resp.StatusCode<200||resp.StatusCode>599||resp.ProtoMajor!=1{return Result{},errors.New("unsupported HTTP response")}
 if resp.StatusCode==301||resp.StatusCode==302||resp.StatusCode==303||resp.StatusCode==307||resp.StatusCode==308{return Result{},errors.New("redirect outside exact fetch")}
 out:=Result{URL:n,Status:resp.StatusCode,Header:resp.Header.Clone()}
 if resp.StatusCode==200{
  out.Body,e=readBounded(resp,kind);if e!=nil{return Result{},e}
 }else if resp.ContentLength>0||resp.ContentLength<0{
  // Never drain arbitrary error/redirect bodies just to reuse a connection.
  return out,nil
 }
 var one [1]byte
 count,err:=resp.Body.Read(one[:])
 if ctx.Err()!=nil{return Result{},ctx.Err()}
 if count!=0||err!=io.EOF{return Result{},errors.New("HTTP body not exhausted")}
 // No pipelining. Any bytes beyond the declared response are suspicious.
 if !resp.Close&&c.reader.Buffered()==0&&stop(){
  if e=c.conn.SetDeadline(time.Time{});e==nil{reuse=true}
 }
 return out,nil
}
func acceptFor(kind Kind)string{
 switch kind{case Robots:return "text/plain";case Sitemap:return "application/xml,text/xml,application/rss+xml,application/atom+xml,application/gzip,application/x-gzip";default:return "text/html,application/xhtml+xml"}
}
