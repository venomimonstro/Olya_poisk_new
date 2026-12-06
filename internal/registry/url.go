// Package registry implements conservative URL normalization for the crawl frontier.
package registry

import (
 "errors"
 "net"
 "net/url"
 "strconv"
 "strings"
 "unicode"
 "unicode/utf8"
)

// Normalize does not establish network safety or crawl permission. It preserves
// query order, escaped path bytes and meaningful parameters. DNS/SSRF checks
// must run separately on every fetch and redirect.
func Normalize(raw string)(string,error){
 if raw=="" || len(raw)>4096 || !utf8.ValidString(raw) || strings.ContainsRune(raw,'\\') || strings.IndexFunc(raw,func(r rune)bool{return unicode.IsControl(r)||unicode.IsSpace(r)})>=0{return "",errors.New("invalid URL")}
 u,err:=url.Parse(raw)
 if err!=nil || u.Opaque!="" || u.User!=nil || u.Host=="" {return "",errors.New("invalid absolute URL")}
 u.Scheme=strings.ToLower(u.Scheme)
 if u.Scheme!="http" && u.Scheme!="https"{return "",errors.New("unsupported scheme")}
 host:=strings.ToLower(strings.TrimSuffix(u.Hostname(),"."))
 if host=="" || strings.Contains(host,"%"){return "",errors.New("invalid host")}
 if ip:=net.ParseIP(host);ip!=nil {
  host=ip.String()
 } else {
  if len(host)>253{return "",errors.New("host too long")}
  for _,label:=range strings.Split(host,"."){
   if len(label)==0||len(label)>63||label[0]=='-'||label[len(label)-1]=='-'{return "",errors.New("invalid DNS label")}
   for _,r:=range label {if !(r>='a'&&r<='z'||r>='0'&&r<='9'||r=='-'){return "",errors.New("host must use ASCII IDNA form")}}
  }
 }
 port:=u.Port()
 if port!="" {
  n,e:=strconv.Atoi(port);if e!=nil||n<1||n>65535{return "",errors.New("invalid port")}
  if (u.Scheme=="http"&&n!=80)||(u.Scheme=="https"&&n!=443){return "",errors.New("unsupported port")}
 }
 if strings.Contains(host,":"){host="["+host+"]"}
 u.Host=host
 u.Fragment="";u.RawFragment=""
 if u.Path==""{u.Path="/"}
 return u.String(),nil
}
