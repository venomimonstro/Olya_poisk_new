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
 Blocked []string `json:"blocked_prefixes"`
 Parallel int `json:"parallel"`
}
func LoadFetch(path string)(FetchConfig,[]netip.Prefix,error){
 var c FetchConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,nil,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.TokenFile==""||c.Parallel<1||c.Parallel>16||len(c.Blocked)<1||len(c.Blocked)>128{return FetchConfig{},nil,errors.New("invalid fetch configuration")}
 prefixes:=make([]netip.Prefix,0,len(c.Blocked))
 for _,s:=range c.Blocked{p,e:=netip.ParsePrefix(s);if e!=nil||p!=p.Masked(){return FetchConfig{},nil,errors.New("invalid blocked network")};prefixes=append(prefixes,p)}
 return c,prefixes,nil
}
