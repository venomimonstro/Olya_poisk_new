package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net"
 "strings"
)

type MetricsConfig struct {
 Listen string `json:"listen"`
 PostgresDSNFile string `json:"postgres_dsn_file"`
 PostgresRole string `json:"postgres_role"`
 Parallel int `json:"parallel"`
}
func LoadMetrics(path,mode string)(MetricsConfig,error){
 var c MetricsConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.PostgresDSNFile==""{return MetricsConfig{},errors.New("invalid metrics configuration")}
 switch mode{
 case "collect":
  host,port,e:=net.SplitHostPort(c.Listen);ip:=net.ParseIP(host)
  if e!=nil||port==""||port=="0"||ip==nil||!ip.IsLoopback()||c.PostgresRole!="oly_metrics"||c.Parallel<1||c.Parallel>16{return MetricsConfig{},errors.New("invalid collector configuration")}
 case "retain":
  if c.Listen!=""||c.Parallel!=0||c.PostgresRole!="oly_metrics_retention"{return MetricsConfig{},errors.New("invalid retention configuration")}
 default:return MetricsConfig{},errors.New("unknown metrics mode")
 }
 return c,nil
}
