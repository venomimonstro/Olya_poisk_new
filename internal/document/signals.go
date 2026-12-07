package document

import (
 "net/url"
 "strings"
)

const MaxHeadings=8192

// CMS evidence is a hint from a public document, never a verified fact or
// permission to fetch, publish, merge entities or identify an organization.
type CMSDetector struct{generator,assets uint8}
var cmsNames=[...]string{"wordpress","bitrix","drupal","joomla","tilda","shopify"}
func cmsBit(name string)uint8{
 for i,v:=range cmsNames{if name==v{return 1<<i}};return 0
}
func ValidCMS(name string,confidence int)bool{
 return name==""&&confidence==0||cmsBit(name)!=0&&(confidence==1||confidence==2)
}
func(d *CMSDetector) Generator(raw string){
 if len(raw)>256{return}
 s:=strings.Fields(strings.ToLower(raw));if len(s)==0{return}
 name:=strings.TrimSuffix(s[0],"!")
 switch name{case "1c-bitrix","1с-битрикс":name="bitrix"}
 d.generator|=cmsBit(name)
}
func(d *CMSDetector) Asset(base *url.URL,raw string){
 if base==nil||len(raw)==0||len(raw)>2048{return}
 u,e:=url.Parse(strings.TrimSpace(raw));if e!=nil{return};u=base.ResolveReference(u)
 if u.User!=nil||u.Scheme!=base.Scheme||u.Host!=base.Host{return}
 p:=u.Path
 switch{
 case strings.HasPrefix(p,"/wp-content/"),strings.HasPrefix(p,"/wp-includes/"):d.assets|=cmsBit("wordpress")
 case strings.HasPrefix(p,"/bitrix/"):d.assets|=cmsBit("bitrix")
 case strings.HasPrefix(p,"/core/misc/drupal"),strings.HasPrefix(p,"/sites/default/files/"):d.assets|=cmsBit("drupal")
 case strings.HasPrefix(p,"/media/system/js/"):d.assets|=cmsBit("joomla")
 }
}
func(d CMSDetector) Result()(string,int){
 all:=d.generator|d.assets
 if all==0||all&(all-1)!=0{return "",0}
 for i,name:=range cmsNames{if all==1<<i{
  if d.generator==all&&d.assets==all{return name,2};return name,1
 }};return "",0
}
