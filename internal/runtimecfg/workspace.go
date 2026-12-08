package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net"
 "strings"
)

type WorkspaceConfig struct{
 Listen string `json:"listen"`
 Origin string `json:"origin"`
 MetricsOrigin string `json:"metrics_origin"`
 DNSResolver string `json:"dns_resolver"`
 PostgresDSNFile string `json:"postgres_dsn_file"`
 PostgresRole string `json:"postgres_role"`
 Parallel int `json:"parallel"`
 SyncEnabled bool `json:"sync_enabled"`
}
func LoadWorkspace(path string)(WorkspaceConfig,error){
 var c WorkspaceConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.PostgresDSNFile==""||c.PostgresRole!="oly_workspace"||c.Origin==""||c.Parallel<1||c.Parallel>8{return WorkspaceConfig{},errors.New("invalid workspace configuration")}
 h,p,e:=net.SplitHostPort(c.Listen);ip:=net.ParseIP(h)
 if e!=nil||p==""||p=="0"||ip==nil||!ip.IsLoopback(){return WorkspaceConfig{},errors.New("workspace listener must be loopback")}
 h,p,e=net.SplitHostPort(c.DNSResolver);ip=net.ParseIP(h)
 if e!=nil||p!="53"||ip==nil||!ip.IsLoopback(){return WorkspaceConfig{},errors.New("explicit loopback DNS resolver required")}
 return c,nil
}
