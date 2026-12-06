package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net"
 "strings"
)

type IdentityConfig struct{
 Listen string `json:"listen"`
 Origin string `json:"origin"`
 PostgresDSNFile string `json:"postgres_dsn_file"`
 PostgresRole string `json:"postgres_role"`
 OTPKeyFile string `json:"otp_key_file"`
 SMTPHost string `json:"smtp_host"`
 SMTPUser string `json:"smtp_user"`
 SMTPPasswordFile string `json:"smtp_password_file"`
 SMTPFrom string `json:"smtp_from"`
 Parallel int `json:"parallel"`
}
func LoadIdentity(path,mode string)(IdentityConfig,error){
 var c IdentityConfig
 raw,e:=readFile(path,16384,false);if e!=nil{return c,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||c.PostgresDSNFile==""{return IdentityConfig{},errors.New("invalid identity configuration")}
 switch mode{
 case "serve":
  host,port,e:=net.SplitHostPort(c.Listen);ip:=net.ParseIP(host)
  if e!=nil||port==""||port=="0"||ip==nil||!ip.IsLoopback()||c.PostgresRole!="oly_identity"||c.Origin==""||c.OTPKeyFile==""||c.SMTPHost==""||c.SMTPUser==""||c.SMTPPasswordFile==""||c.SMTPFrom==""||c.Parallel<1||c.Parallel>8{return IdentityConfig{},errors.New("invalid identity service configuration")}
 case "retain":
  if c.PostgresRole!="oly_identity_retention"||c.Listen!=""||c.Origin!=""||c.OTPKeyFile!=""||c.SMTPHost!=""||c.SMTPUser!=""||c.SMTPPasswordFile!=""||c.SMTPFrom!=""||c.Parallel!=0{return IdentityConfig{},errors.New("invalid identity retention configuration")}
 default:return IdentityConfig{},errors.New("unknown identity mode")
 }
 return c,nil
}
