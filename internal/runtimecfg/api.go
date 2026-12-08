package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net"
 "strings"
)

type APIConfig struct{
 GrowthOrigin string `json:"growth_origin"`
 Listen string `json:"listen"`
 IndexEndpoint string `json:"index_endpoint"`
 IndexUser string `json:"index_user"`
 IndexPasswordFile string `json:"index_password_file"`
 AccessDSNFile string `json:"access_dsn_file"`
 SearchDSNFile string `json:"search_dsn_file"`
 BusinessDSNFile string `json:"business_dsn_file"`
 RegistryLimit int `json:"registry_limit"`
 Parallel int `json:"parallel"`
}
func LoadAPI(path string)(APIConfig,error){
 var c APIConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.AccessDSNFile==""||c.SearchDSNFile==""||c.BusinessDSNFile==""||
 c.IndexPasswordFile==""||c.IndexUser==""||c.IndexUser=="root"||c.RegistryLimit<1||c.RegistryLimit>500000||c.Parallel<1||c.Parallel>8{return APIConfig{},errors.New("invalid API configuration")}
 host,port,e:=net.SplitHostPort(c.Listen);ip:=net.ParseIP(host)
 if e!=nil||port==""||port=="0"||ip==nil||!ip.IsLoopback(){return APIConfig{},errors.New("API listener must be loopback")}
 return c,nil
}
