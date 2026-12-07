package document

import (
 "strings"
 "testing"
)
func TestStructuredRevision(t *testing.T){
 body:=strings.Repeat("описание товара технические характеристики ",30)
 a,e:=Prepare(Input{Body:body});if e!=nil{t.Fatal(e)}
 var d StructuredDetector;d.Add([]byte("{\"@context\":\"https://schema.org\",\"@type\":\"Product\",\"sku\":\"ONE\"}"))
 mask,key:=d.Result("https://example.org")
 b,e:=Prepare(Input{Body:body,SchemaTypes:mask,EntityKey:key})
 if e!=nil||b.ProductKey()!=key||b.ContentHash!=a.ContentHash||b.RevisionHash==a.RevisionHash{t.Fatal(b,e)}
 c,e:=Prepare(Input{Body:body,SchemaTypes:mask|SchemaService,EntityKey:key})
 if e!=nil||c.RevisionHash==b.RevisionHash||c.ContentHash!=b.ContentHash{t.Fatal(c,e)}
 other,e:=Prepare(Input{Body:body,SchemaTypes:SchemaProduct,EntityKey:"product:"+strings.Repeat("0",64)})
 if e!=nil||NearCandidate(b,other){t.Fatal("different product keys merged",e)}
 for _,in:=range []Input{{Body:body,SchemaTypes:-1},{Body:body,SchemaTypes:32},{Body:body,SchemaTypes:SchemaProduct,EntityKey:"raw SKU"},{Body:body,SchemaTypes:SchemaArticle,EntityKey:key}}{
  if _,e:=Prepare(in);e==nil{t.Fatal("invalid structured input",in.SchemaTypes)}
 }
}
