package document

import (
 "encoding/json"
 "errors"
 "net/url"
 "regexp"
 "strings"
 "time"
)

// Facts are bounded publisher-declared evidence, not independently verified
// prices, addresses or identities. Never fetch URLs, execute markup or use
// arbitrary structured data as document body.
type Facts struct{
 ProductName string `json:"product_name,omitempty"`
 Picture string `json:"picture,omitempty"`
 Brand string `json:"brand,omitempty"`
 Model string `json:"model,omitempty"`
 Price string `json:"price,omitempty"`
 Currency string `json:"currency,omitempty"`
 Availability string `json:"availability,omitempty"`
 ValidUntil string `json:"valid_until,omitempty"`
 Organization string `json:"organization,omitempty"`
 Address string `json:"address,omitempty"`
 Service string `json:"service,omitempty"`
 Published string `json:"published,omitempty"`
}
var pricePattern=regexp.MustCompile("^[0-9]{1,14}([.][0-9]{1,2})?$")
func factText(v any,limit int)string{
 s,ok:=v.(string);if !ok{return ""}
 s,e:=clean(s,limit);if e!=nil||strings.ContainsAny(s,"<>") {return ""}
 return s
}
func simpleMap(v any)map[string]any{
 m,ok:=v.(map[string]any);if !ok{return nil}
 if c,exists:=m["@context"];exists&&!schemaContext(c){return nil}
 return m
}
func singleMap(v any)map[string]any{
 if a,ok:=v.([]any);ok{if len(a)!=1{return nil};v=a[0]}
 return simpleMap(v)
}
func schemaName(v any)string{
 s,_:=v.(string)
 return strings.TrimPrefix(strings.TrimPrefix(s,"https://schema.org/"),"http://schema.org/")
}
func priceValue(v any)string{
 var s string
 switch x:=v.(type){case string:s=x;case json.Number:s=string(x);default:return ""}
 if !pricePattern.MatchString(s)||strings.Trim(s,"0.")==""{return ""}
 return s
}
func currencyValue(v any)string{
 s,_:=v.(string)
 switch s{case "RUR":return "RUB";case "RUB","USD","EUR","KZT","BYN","CNY":return s}
 return ""
}
func availabilityValue(v any)string{
 switch schemaName(v){case "InStock","LimitedAvailability":return "yes";case "OutOfStock","SoldOut","Discontinued":return "no"}
 return ""
}
func publicationDate(v any)string{
 s,ok:=v.(string);if !ok||len(s)>40{return ""}
 for _,layout:=range []string{time.RFC3339,"2006-01-02"}{
  if t,e:=time.Parse(layout,s);e==nil&&t.Year()>=1900&&t.Year()<=2100{return t.Format("2006-01-02")}
 }
 return ""
}
// If an explicit offer URL is supplied it must resolve to this exact page.
// Multiple offers and AggregateOffer are not an unambiguous single price.
func sameOfferPage(v any,source string)bool{
 if v==nil{return true}
 raw,ok:=v.(string);if !ok||raw==""||len(raw)>4096{return false}
 a,e:=url.Parse(source);if e!=nil||a.Host==""{return false}
 b,e:=url.Parse(raw);if e!=nil{return false}
 return a.ResolveReference(b).String()==source
}
func(d StructuredDetector) Facts(source string)Facts{
 var f Facts
 if d.incomplete{return f}
 if d.products==1{
  p:=d.product
  f.ProductName=factText(p["name"],512)
  f.Picture=productPicture(p["image"],source)
  f.Brand=factText(p["brand"],128)
  if b:=simpleMap(p["brand"]);b!=nil&&(schemaName(b["@type"])=="Brand"||schemaName(b["@type"])=="Organization"){f.Brand=factText(b["name"],128)}
  f.Model=factText(p["model"],128)
  if o:=singleMap(p["offers"]);o!=nil&&schemaName(o["@type"])=="Offer"&&sameOfferPage(o["url"],source){
   f.Price=priceValue(o["price"]);f.Currency=currencyValue(o["priceCurrency"])
   if f.Price==""||f.Currency==""{f.Price="";f.Currency=""}
   f.Availability=availabilityValue(o["availability"])
   if v,exists:=o["priceValidUntil"];exists{
    // Accept only a date, not an ambiguous timestamp or arbitrary text.
    raw,_:=v.(string);if len(raw)==10&&publicationDate(raw)==raw{f.ValidUntil=raw}else{f.Price="";f.Currency="";f.Availability=""}
   }
  }
 }
 if d.organizations==1{
  o:=d.organization
  f.Organization=factText(o["name"],512)
  if a:=simpleMap(o["address"]);a!=nil&&schemaName(a["@type"])=="PostalAddress"{
   var parts []string
   for _,k:=range []string{"addressCountry","addressRegion","addressLocality","streetAddress","postalCode"}{if s:=factText(a[k],200);s!=""{parts=append(parts,s)}}
   f.Address=factText(strings.Join(parts,", "),1024)
  }else if a:=factText(o["address"],1024);a!=""{f.Address=a}
 }
 if d.services==1{f.Service=factText(d.service["name"],512)}
 if d.articles==1{f.Published=publicationDate(d.article["datePublished"])}
 return f
}
func(f Facts) encode(mask int)(string,error){
 // Revalidate at the durable boundary; malformed optional facts do not
 // enter the index. The extractor already normalizes fields.
 if f==(Facts{}){return "{}",nil}
 for _,v:=range []struct{s string;n int}{{f.ProductName,512},{f.Brand,128},{f.Model,128},{f.Organization,512},{f.Address,1024},{f.Service,512}}{if factText(v.s,v.n)!=v.s{return "",ErrFacts}}
 if (f.Picture!=""||f.ProductName!=""||f.Brand!=""||f.Model!=""||f.Price!=""||f.Currency!=""||f.Availability!=""||f.ValidUntil!="")&&mask&SchemaProduct==0{return "",ErrFacts}
 if (f.Organization!=""||f.Address!="")&&mask&(SchemaOrganization|SchemaLocalBusiness)==0{return "",ErrFacts}
 if f.Service!=""&&mask&SchemaService==0||f.Published!=""&&(mask&SchemaArticle==0||publicationDate(f.Published)!=f.Published){return "",ErrFacts}
 if (f.Price=="")!=(f.Currency=="")||f.Price!=""&&(priceValue(f.Price)!=f.Price||currencyValue(f.Currency)!=f.Currency){return "",ErrFacts}
 if f.Availability!=""&&f.Availability!="yes"&&f.Availability!="no"{return "",ErrFacts}
 if f.ValidUntil!=""&&publicationDate(f.ValidUntil)!=f.ValidUntil{return "",ErrFacts}
 if f.Picture!=""&&ImageURL(f.Picture,f.Picture)!=f.Picture{return "",ErrFacts}
 raw,e:=json.Marshal(f);return string(raw),e
}

var ErrFacts=errors.New("invalid structured facts")
