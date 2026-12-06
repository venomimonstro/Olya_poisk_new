package fetch

import (
 "context"
 "net/netip"
 "net/url"
 "testing"
)

type resolverFunc func(context.Context,string,string)([]netip.Addr,error)
func(f resolverFunc)LookupNetIP(c context.Context,n,h string)([]netip.Addr,error){return f(c,n,h)}
func TestExplicitResolver(t *testing.T){
 gate:=func(context.Context,*url.URL)error{return nil}
 if _,e:=NewClientWithResolver(nil,gate,nil);e==nil{t.Fatal("nil resolver accepted")}
 calls:=0
 resolver:=resolverFunc(func(_ context.Context,network,host string)([]netip.Addr,error){
  calls++;if network!="ip"||host!="example.org"{t.Fatal(network,host)}
  return []netip.Addr{netip.MustParseAddr("8.8.8.8"),netip.MustParseAddr("127.0.0.1")},nil
 })
 c,e:=NewClientWithResolver(nil,gate,resolver);if e!=nil{t.Fatal(e)}
 if _,e=c.Get(context.Background(),"https://example.org/","","");e==nil||calls!=1{t.Fatal("mixed DNS answers accepted",e,calls)}
}
