package sitemap

import (
 "bytes"
 "context"
 "encoding/xml"
 "errors"
 "io"
 "regexp"
 "sort"
 "strings"
 "time"
 "unicode/utf8"

 "golang.org/x/net/html/charset"
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxFeedOffers=2000
const MaxFeedPages=32

// ProductOffer is a bounded merchant observation. URL discovery and eventual
// publication still require the normal approved source, robots and page lease.
type ProductOffer struct{
 URL string `json:"url"`
 Title string `json:"title"`
 BrandModel string `json:"brand_model"`
 Price string `json:"price"`
 Currency string `json:"currency"`
 Availability string `json:"availability"`
 Picture string `json:"picture"`
}

func ymlDecoder(body []byte)*xml.Decoder{
 d:=xml.NewDecoder(bytes.NewReader(body));d.Strict=true
 d.CharsetReader=func(label string,input io.Reader)(io.Reader,error){
  switch strings.ToLower(strings.TrimSpace(label)){case "windows-1251","cp1251","utf-8","utf8":return charset.NewReaderLabel(label,input)}
  return nil,errors.New("unsupported YML encoding")
 }
 return d
}
func safeYMLDoctype(raw string)bool{
 // Go's XML decoder never resolves an external DTD. Recognize only the
 // conventional inert declaration, not arbitrary XML directives or entities.
 s:=strings.TrimSpace(raw)
 if s=="DOCTYPE yml_catalog"{return true}
 if strings.ContainsAny(s,"[]<>"){return false}
 if !strings.HasPrefix(s,"DOCTYPE yml_catalog SYSTEM "){return false}
 v:=strings.TrimSpace(strings.TrimPrefix(s,"DOCTYPE yml_catalog SYSTEM "))
 if len(v)<2||len(v)>300||(v[0]!='"'&&v[0]!='\'')||v[len(v)-1]!=v[0]{return false}
 v=v[1:len(v)-1]
 return v=="shops.dtd"||v=="https://yandex.ru/support/marketplace/assortment/shops.dtd"||v=="http://partner.market.yandex.ru/pages/help/shops.dtd"
}
func isYML(body []byte)(bool,error){
 d:=ymlDecoder(body)
 for i:=0;i<32;i++{t,e:=d.Token();if e!=nil{return false,e};if v,ok:=t.(xml.StartElement);ok{return v.Name.Local=="yml_catalog"&&v.Name.Space=="",nil}}
 return false,errors.New("XML preamble limit")
}
func boundedText(s string,max int)string{
 s=strings.Join(strings.Fields(s)," ")
 if !utf8.ValidString(s){return ""}
 if len(s)>max{n:=max;for n>0&&!utf8.RuneStart(s[n]){n--};s=s[:n]}
 return strings.TrimSpace(s)
}
var pricePattern=regexp.MustCompile("^[0-9]{1,14}([.,][0-9]{1,2})?$")
func finishOffer(source string,fields map[string]string,available string)(ProductOffer,bool){
 v:=ProductOffer{URL:discovery.PageCandidate(source,fields["url"]),Availability:available}
 if v.URL==""{return v,false}
 v.BrandModel=boundedText(fields["vendor"]+" "+fields["model"],512)
 v.Title=boundedText(fields["name"],1024)
 if v.Title==""{v.Title=boundedText(fields["typePrefix"]+" "+v.BrandModel,1024)}
 if v.Title==""{return v,false}
 // Keep the genuine model field visible when the merchant omitted it from name.
 if m:=boundedText(fields["model"],128);m!=""&&!strings.Contains(strings.ToLower(v.Title),strings.ToLower(m)){v.Title=boundedText(v.Title+" — "+m,1024)}
 price:=strings.ReplaceAll(strings.TrimSpace(fields["price"]),",",".")
 currency:=strings.ToUpper(strings.TrimSpace(fields["currencyId"]));if currency=="RUR"{currency="RUB"}
 switch currency{case "RUB","USD","EUR","KZT","BYN","CNY":default:currency=""}
 if pricePattern.MatchString(price)&&strings.Trim(price,"0.")!=""&&currency!=""{v.Price=price;v.Currency=currency}
 if raw:=strings.TrimSpace(fields["picture"]);len(raw)<=2048&&strings.HasPrefix(raw,"https://"){if n,e:=registry.Normalize(raw);e==nil{v.Picture=n}}
 return v,true
}
func planYML(ctx context.Context,source string,body []byte,now time.Time)(Traversal,error){
 out:=Traversal{ProductFeed:true}
 d:=ymlDecoder(body);depth,nodes,shops,lists:=0,0,0,0
 stack:=make([]string,0,12);closed:=false;doctype:=false;inOffer:=false
 fields:=map[string]string{};available:="";field:="";var value strings.Builder;bad:=false
 seen:=map[string]bool{}
 for{
  if ctx.Err()!=nil{return Traversal{},ctx.Err()}
  tok,e:=d.Token();if e==io.EOF{break};if e!=nil{return Traversal{},e}
  nodes++;if nodes>500000{return Traversal{},errors.New("YML token limit")}
  switch t:=tok.(type){
  case xml.Directive:
   if depth!=0||closed||doctype||!safeYMLDoctype(string(t)){return Traversal{},errors.New("unsupported YML directive")};doctype=true
  case xml.StartElement:
   depth++;if depth>20||len(t.Attr)>64||closed{return Traversal{},errors.New("YML structure limit")}
   for _,a:=range t.Attr{if a.Name.Space=="http://www.w3.org/XML/1998/namespace"&&a.Name.Local=="base"{return Traversal{},errors.New("YML xml:base unsupported")}}
   stack=append(stack,t.Name.Local)
   if depth==1&&(t.Name.Local!="yml_catalog"||t.Name.Space!=""){return Traversal{},errors.New("invalid YML root")}
   if depth==2&&t.Name.Local=="shop"&&t.Name.Space==""{shops++;if shops!=1{return Traversal{},errors.New("multiple YML shops")}}
   if depth==3&&stack[1]=="shop"&&t.Name.Local=="offers"&&t.Name.Space==""{lists++;if lists!=1{return Traversal{},errors.New("multiple YML offer lists")}}
   if depth==4&&stack[1]=="shop"&&stack[2]=="offers"&&t.Name.Local=="offer"&&t.Name.Space==""{
    inOffer=true;fields=map[string]string{};available="";bad=false
    for _,a:=range t.Attr{if a.Name.Space==""&&a.Name.Local=="available"{switch strings.ToLower(a.Value){case "true","1":available="yes";case "false","0":available="no"}}}
   }else if inOffer&&depth==5&&t.Name.Space==""{
    switch t.Name.Local{case "url","name","typePrefix","vendor","model","price","currencyId","picture":
     if _,exists:=fields[t.Name.Local];exists{if t.Name.Local!="picture"{bad=true};break}
     field=t.Name.Local;value.Reset()
    }
   }else if field!=""{bad=true}
  case xml.CharData:
   if field!=""{if value.Len()+len(t)>4096{bad=true}else{value.Write(t)}}else if depth==0&&strings.TrimSpace(string(t))!=""{return Traversal{},errors.New("unexpected YML text")}
  case xml.EndElement:
   if depth==5&&field!=""{fields[field]=value.String();field=""}
   if depth==4&&inOffer{
    inOffer=false;out.Entries++;if out.Entries>50000{return Traversal{},errors.New("YML entry limit")}
    if bad{out.Partial=true}else if v,ok:=finishOffer(source,fields,available);ok&&!seen[v.URL]{
     if len(out.Offers)>=MaxFeedOffers{out.Partial=true}else{out.Offers=append(out.Offers,v);seen[v.URL]=true}
    }else{out.Partial=true}
   }
   if depth==1{closed=true};if depth<1{return Traversal{},errors.New("invalid YML close")};stack=stack[:len(stack)-1];depth--
  }
 }
 if !closed||depth!=0||shops!=1||lists!=1{return Traversal{},errors.New("incomplete YML")}
 epoch:=uint64(now.Unix()/86400)
 sort.SliceStable(out.Offers,func(i,j int)bool{
  a,b:=out.Offers[i],out.Offers[j];if (a.Availability=="no")!=(b.Availability=="no"){return a.Availability!="no"}
  return groupLess(epoch,a.URL,b.URL)
 })
 for _,v:=range out.Offers{if v.Availability!="no"&&len(out.Pages)<MaxFeedPages{out.Pages=append(out.Pages,v.URL)}}
 if len(out.Pages)<len(out.Offers){out.Partial=true}
 return out,nil
}
