package fetch

import(
 "bufio"
 "context"
 "errors"
 "fmt"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)

func TestPoolReuseAndFreshDNS(t *testing.T){
 lookups,permits,dials:=0,0,0
 blocked:=false
 resolver:=resolverFunc(func(context.Context,string,string)([]netip.Addr,error){
  lookups++
  ips:=[]netip.Addr{netip.MustParseAddr("8.8.8.8")}
  if blocked{ips=append(ips,netip.MustParseAddr("127.0.0.1"))};return ips,nil
 })
 pool,e:=NewPool(nil,resolver,1);if e!=nil{t.Fatal(e)};defer pool.Close()
 var requests atomic.Int32
 pool.dial=func(_ context.Context,network,address string)(net.Conn,error){
  dials++;if network!="tcp"||address!="8.8.8.8:80"{t.Fatal(network,address)}
  client,server:=net.Pipe()
  go func(){
   defer server.Close()
   br:=bufio.NewReader(server)
   for{
    req,e:=http.ReadRequest(br);if e!=nil{return};req.Body.Close();requests.Add(1)
    if _,e=fmt.Fprint(server,"HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: 2\r\n\r\nok");e!=nil{return}
   }
  }()
  return client,nil
 }
 gate:=func(context.Context,*url.URL)error{permits++;return nil}
 for i:=0;i<2;i++{got,e:=pool.Get(context.Background(),"http://example.org/a","",Page,gate);if e!=nil||string(got.Body)!="ok"{t.Fatal(got,e)}}
 if dials!=1||lookups!=2||permits!=2||requests.Load()!=2{t.Fatal(dials,lookups,permits,requests.Load())}
 blocked=true
 if _,e=pool.Get(context.Background(),"http://example.org/a","",Page,gate);e==nil||dials!=1||lookups!=3||permits!=3||requests.Load()!=2{t.Fatal("mixed DNS reused",e)}
 denied:=errors.New("denied")
 if _,e=pool.Get(context.Background(),"http://example.org/a","",Page,func(context.Context,*url.URL)error{return denied});!errors.Is(e,denied)||lookups!=3{t.Fatal("gate bypass",e)}
}
func TestPoolStaleNeverRetries(t *testing.T){
 pool,e:=NewPool(nil,resolverFunc(func(context.Context,string,string)([]netip.Addr,error){return []netip.Addr{netip.MustParseAddr("8.8.8.8")},nil}),1);if e!=nil{t.Fatal(e)};defer pool.Close()
 dials:=0
 serverDone:=make(chan struct{})
 pool.dial=func(context.Context,string,string)(net.Conn,error){
  dials++;client,server:=net.Pipe()
  go func(){defer close(serverDone);defer server.Close();req,e:=http.ReadRequest(bufio.NewReader(server));if e!=nil{return};req.Body.Close();fmt.Fprint(server,"HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: 2\r\n\r\nok")}()
  return client,nil
 }
 gate:=func(context.Context,*url.URL)error{return nil}
 if _,e=pool.Get(context.Background(),"http://example.org/a","",Page,gate);e!=nil{t.Fatal(e)}
 <-serverDone
 if _,e=pool.Get(context.Background(),"http://example.org/a","",Page,gate);e==nil||dials!=1{t.Fatal("unexpected retry",dials,e)}
}
func TestPoolHeaderBudget(t *testing.T){
 pool,e:=NewPool(nil,resolverFunc(func(context.Context,string,string)([]netip.Addr,error){return []netip.Addr{netip.MustParseAddr("8.8.8.8")},nil}),1);if e!=nil{t.Fatal(e)};defer pool.Close()
 pool.dial=func(context.Context,string,string)(net.Conn,error){
  client,server:=net.Pipe()
  go func(){defer server.Close();req,e:=http.ReadRequest(bufio.NewReader(server));if e!=nil{return};req.Body.Close();fmt.Fprint(server,"HTTP/1.1 200 OK\r\nX-Large: "+strings.Repeat("x",70<<10)+"\r\nContent-Length: 0\r\n\r\n")}()
  return client,nil
 }
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 if _,e=pool.Get(ctx,"http://example.org/a","",Page,func(context.Context,*url.URL)error{return nil});e==nil{t.Fatal("oversized headers accepted")}
}
