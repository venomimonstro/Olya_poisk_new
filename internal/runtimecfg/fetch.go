package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net/netip"
 "strings"
)

type FetchConfig struct{
 TokenFile string `json:"token_file"`
 DNSResolver string `json:"dns_resolver"`
 Blocked []string `json:"blocked_prefixes"`
 Parallel int `json:"parallel"`
 ReuseConnections bool `json:"reuse_connections"`
}
func LoadFetch(path string)(FetchConfig,[]netip.Prefix,error){
 var c FetchConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,nil,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.TokenFile==""||c.Parallel<1||c.Parallel>24||len(c.Blocked)<1||len(c.Blocked)>128{return FetchConfig{},nil,errors.New("invalid fetch configuration")}
 resolver,e:=netip.ParseAddr(c.DNSResolver);if e!=nil||!resolver.IsLoopback()||resolver.Is4In6()||resolver.Zone()!=""{return FetchConfig{},nil,errors.New("explicit loopback DNS resolver required")}
 prefixes:=make([]netip.Prefix,0,len(c.Blocked))
 for _,s:=range c.Blocked{p,e:=netip.ParsePrefix(s);if e!=nil||p!=p.Masked()||p.Bits()==0||p.Overlaps(netip.MustParsePrefix("::ffff:0:0/96")){return FetchConfig{},nil,errors.New("invalid blocked network")};prefixes=append(prefixes,p)}
 return c,prefixes,nil
}
