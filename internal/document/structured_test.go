package document

import (
 "strings"
 "testing"
)
func TestStructuredEvidence(t *testing.T){
 var d StructuredDetector
 d.Add([]byte(`{"@context":"https://schema.org","@graph":[{"@type":"Product","sku":"ABC-1"},{"@type":["Organization","LocalBusiness"]},{"@type":"NewsArticle"},{"@type":"Service"}]}`))
 mask,key:=d.Result("https://example.org");if mask!=SchemaMask||!strings.HasPrefix(key,"product:")||len(key)!=72||strings.Contains(key,"ABC-1"){t.Fatal(mask,key)}
 _,other:=d.Result("https://other.org");if other==key{t.Fatal("cross-origin identity")}
 d.Add([]byte(`{"@context":"https://schema.org","@type":"Product","sku":"ABC-2"}`));if _,k:=d.Result("https://example.org");k!=""{t.Fatal("ambiguous SKU")}
}
func TestStructuredReject(t *testing.T){
 for _,raw:=range []string{
 `{"@context":"https://evil.example","@type":"Product","sku":"ABC"}`,
 `{"@context":"https://schema.org","@type":"Product","@type":"Service","sku":"ABC"}`,
 `{"@context":"https://schema.org","@type":"Product","sku":"ABC"} {}`,
 `{"@context":"https://schema.org","@graph":[{"@context":{"Product":"evil"},"@type":"Product","sku":"ABC"}]}`,
 strings.Repeat("[",18)+"0"+strings.Repeat("]",18),
 strings.Repeat("x",MaxStructuredBlock+1),
 }{var d StructuredDetector;d.Add([]byte(raw));if m,k:=d.Result("https://example.org");m!=0||k!=""{t.Fatal("invalid evidence accepted",m,k)}}
}
func TestStructuredLimits(t *testing.T){
 var d StructuredDetector
 d.Add([]byte(`{"@context":"https://schema.org","@type":"Product","sku":"ABC"}`))
 if _,k:=d.Result("https://example.org");k==""{t.Fatal("missing key")}
 for i:=1;i<=MaxStructuredBlocks;i++{d.Add([]byte(`{"@context":"https://schema.org","@type":"Service"}`))}
 if m,k:=d.Result("https://example.org");m!=SchemaProduct|SchemaService||k!=""{t.Fatal(m,k)}
}
