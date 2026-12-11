package document

import (
 "net"
 "net/url"
 "strings"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// ImageURL allows only a bounded HTTPS image address on the exact seller
// hostname. The server never fetches it. Cross-host CDNs require a future
// explicit verified mapping; arbitrary third-party trackers are excluded.
func ImageURL(raw,source string) string {
 if len(raw)>2048||!strings.HasPrefix(raw,"https://"){return ""}
 n,e:=registry.Normalize(raw);if e!=nil{return ""}
 u,e:=url.Parse(n);if e!=nil||u.Scheme!="https"||u.Path=="/"{return ""}
 a,e:=url.Parse(source);if e!=nil||a.User!=nil||u.Hostname()!=a.Hostname()||net.ParseIP(u.Hostname())!=nil||!strings.Contains(u.Hostname(),"."){return ""}
 for _,suffix:=range []string{".localhost",".local",".internal",".invalid",".test",".onion",".home.arpa"}{if strings.HasSuffix(u.Hostname(),suffix){return ""}}
 return n
}
func productPicture(v any,source string) string{
 if list,ok:=v.([]any);ok{
  // A single representative image is enough; never retain the entire gallery.
  if len(list)==0||len(list)>32{return ""};v=list[0]
 }
 if m:=simpleMap(v);m!=nil&&schemaName(m["@type"])=="ImageObject"{v=m["contentUrl"];if v==nil{v=m["url"]}}
 s,ok:=v.(string);if !ok||len(s)>2048{return ""}
 a,e:=url.Parse(source);if e!=nil{return ""};u,e:=url.Parse(s);if e!=nil{return ""}
 return ImageURL(a.ResolveReference(u).String(),source)
}
