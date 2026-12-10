package document

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "strings"
)

const MaxStructuredBlock=64<<10
const MaxStructuredBlocks=8
const (
 SchemaProduct=1<<iota
 SchemaOrganization
 SchemaLocalBusiness
 SchemaArticle
 SchemaService
 SchemaMask=SchemaProduct|SchemaOrganization|SchemaLocalBusiness|SchemaArticle|SchemaService
)

// StructuredDetector retains only bounded, unverified page-level hints.
// Never resolves JSON-LD contexts or treats declared entities as verified facts.
type StructuredDetector struct {
 mask int
 blocks,products int
 sku string
 incomplete bool
 product,organization,service,article map[string]any
 organizations,services,articles int
}
var skuPattern=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// strictValue bounds depth and token work and rejects ambiguous duplicate keys.
func strictValue(d *json.Decoder,depth int,budget *int)(any,error){
 if depth>16||*budget<=0{return nil,errors.New("JSON-LD budget exceeded")}
 *budget--
 t,e:=d.Token();if e!=nil{return nil,e}
 switch t{
 case json.Delim('{'):
  m:=map[string]any{}
  for d.More(){
   if *budget<=0{return nil,errors.New("JSON-LD budget exceeded")};*budget--
   k,e:=d.Token();if e!=nil{return nil,e};key,ok:=k.(string);if !ok{return nil,errors.New("invalid JSON key")}
   if _,ok=m[key];ok{return nil,errors.New("duplicate JSON key")}
   v,e:=strictValue(d,depth+1,budget);if e!=nil{return nil,e};m[key]=v
  }
  end,e:=d.Token();if e!=nil||end!=json.Delim('}'){return nil,errors.New("invalid JSON object")};return m,nil
 case json.Delim('['):
  var a []any;for d.More(){v,e:=strictValue(d,depth+1,budget);if e!=nil{return nil,e};a=append(a,v)}
  end,e:=d.Token();if e!=nil||end!=json.Delim(']'){return nil,errors.New("invalid JSON array")};return a,nil
 case json.Delim('}'),json.Delim(']'):return nil,errors.New("unexpected JSON delimiter")
 default:return t,nil
 }
}
func schemaContext(v any)bool{
 s,ok:=v.(string);return ok&&(s=="https://schema.org"||s=="https://schema.org/"||s=="http://schema.org"||s=="http://schema.org/")
}
func schemaType(v any)int{
 s,ok:=v.(string);if !ok{return 0}
 s=strings.TrimPrefix(strings.TrimPrefix(s,"https://schema.org/"),"http://schema.org/")
 switch s{
 case "Product":return SchemaProduct
 case "Organization","Corporation":return SchemaOrganization
 case "LocalBusiness","Store","Restaurant","AutoRepair","BeautySalon","Dentist":return SchemaLocalBusiness
 case "Article","NewsArticle","BlogPosting":return SchemaArticle
 case "Service":return SchemaService
 };return 0
}
func(d *StructuredDetector) inspect(v any,inherited bool,depth int){
 if depth>4{d.incomplete=true;return}
 switch x:=v.(type){
 case []any:for _,item:=range x{d.inspect(item,inherited,depth+1)}
 case map[string]any:
  trusted:=inherited;if c,ok:=x["@context"];ok{trusted=schemaContext(c)}
  // Unknown or custom contexts can redefine terms. Never interpret them.
  if !trusted{d.incomplete=true;return}
  mask:=0
  switch types:=x["@type"].(type){case []any:for _,t:=range types{mask|=schemaType(t)};default:mask=schemaType(types)}
  d.mask|=mask
  if mask&SchemaProduct!=0{d.product=x}
  if mask&(SchemaOrganization|SchemaLocalBusiness)!=0{d.organizations++;d.organization=x}
  if mask&SchemaService!=0{d.services++;d.service=x}
  if mask&SchemaArticle!=0{d.articles++;d.article=x}
  if mask&SchemaProduct!=0{
   d.products++;sku,_:=x["sku"].(string);if d.products==1&&skuPattern.MatchString(sku){d.sku=sku}else{d.sku=""}
  }
  // Only root entities and explicit @graph; nested offers/reviews are not facts.
  if graph,ok:=x["@graph"];ok{d.inspect(graph,trusted,depth+1)}
 default:d.incomplete=true
 }
}
func(d *StructuredDetector) Add(raw []byte){
 if d.blocks>=MaxStructuredBlocks{d.incomplete=true;return};d.blocks++
 if len(raw)==0||len(raw)>MaxStructuredBlock{d.incomplete=true;return}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.UseNumber();budget:=4096
 v,e:=strictValue(dec,0,&budget);if e!=nil{d.incomplete=true;return}
 if _,e=dec.Token();e!=io.EOF{d.incomplete=true;return}
 d.inspect(v,false,0)
}
// Result never exports a raw SKU. A unique product identifier is scoped to
// the exact origin, and ambiguous or incomplete markup disables the hint.
func(d StructuredDetector) Result(origin string)(int,string){
 if d.incomplete||d.products!=1||d.sku==""||origin==""{return d.mask,""}
 sum:=sha256.Sum256([]byte("aionet-product-v1\x00"+origin+"\x00"+d.sku))
 return d.mask,"product:"+hex.EncodeToString(sum[:])
}

var structuredProductKey=regexp.MustCompile(`^product:[a-f0-9]{64}$`)

// ProductKey returns only a validated hash-shaped key, never a legacy raw
// entity identifier. Database storage applies the same structural constraint.
func(p Prepared) ProductKey()string{
 if p.SchemaTypes&SchemaProduct!=0&&structuredProductKey.MatchString(p.EntityKey){return p.EntityKey}
 return ""
}
