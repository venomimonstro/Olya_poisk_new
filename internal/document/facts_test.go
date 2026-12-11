package document
import("testing")
func TestStructuredFacts(t *testing.T){
 var d StructuredDetector
 d.Add([]byte(`{"@context":"https://schema.org","@graph":[{"@type":"Product","name":"Товар","brand":{"@type":"Brand","name":"Brand"},"model":"X5","offers":{"@type":"Offer","price":1200.50,"priceCurrency":"RUR","availability":"https://schema.org/InStock","url":"/item"}},{"@type":"LocalBusiness","name":"Компания","address":{"@type":"PostalAddress","addressLocality":"Москва","streetAddress":"ул. Ленина 10"}},{"@type":"Service","name":"Доставка"},{"@type":"Article","datePublished":"2025-01-02T10:00:00Z"}]}`))
 f:=d.Facts("https://example.org/item")
 if f.Price!="1200.50"||f.Currency!="RUB"||f.Availability!="yes"||f.Brand!="Brand"||f.Model!="X5"||f.Address!="Москва, ул. Ленина 10"||f.Service!="Доставка"||f.Published!="2025-01-02"{t.Fatal(f)}
 if _,e:=f.encode(SchemaMask);e!=nil{t.Fatal(e)}
 if f=d.Facts("https://example.org/other");f.Price!=""||f.Availability!=""{t.Fatal("different offer URL",f)}
}
func TestAmbiguousAndInvalidOffers(t *testing.T){
 for _,offer:=range []string{
 `{"@type":"AggregateOffer","lowPrice":10,"priceCurrency":"RUB"}`,
 `[{"@type":"Offer","price":10,"priceCurrency":"RUB"},{"@type":"Offer","price":20,"priceCurrency":"RUB"}]`,
 `{"@type":"Offer","price":"1e8","priceCurrency":"RUB"}`,
 `{"@type":"Offer","price":"0.00","priceCurrency":"RUB"}`,
 `{"@type":"Offer","price":100,"priceCurrency":"XYZ"}`,
 `{"@type":"Offer","price":100,"priceCurrency":"RUB","@context":{"price":"custom"}}`,
 }{
 var d StructuredDetector;d.Add([]byte(`{"@context":"https://schema.org","@type":"Product","offers":`+offer+"}"))
 if f:=d.Facts("https://example.org/");f.Price!=""||f.Currency!=""{t.Fatal(offer,f)}
 }
}
func TestFactsRevision(t *testing.T){
 a,e:=Prepare(Input{Body:"Товар",SchemaTypes:SchemaProduct,Facts:Facts{Price:"100",Currency:"RUB"}});if e!=nil{t.Fatal(e)}
 b,e:=Prepare(Input{Body:"Товар",SchemaTypes:SchemaProduct,Facts:Facts{Price:"200",Currency:"RUB"}})
 if e!=nil||a.ContentHash!=b.ContentHash||a.RevisionHash==b.RevisionHash{t.Fatal(b,e)}
 if _,e=Prepare(Input{Body:"Текст",Facts:Facts{Price:"100",Currency:"RUB"}});e==nil{t.Fatal("untyped offer")}
}

func TestOfferValidity(t *testing.T){
 for _,tc:=range []struct{date,price,until string}{{"2025-01-02","100","2025-01-02"},{"invalid","",""},{"2025-01-02T10:00:00Z","",""}}{
  var d StructuredDetector
  d.Add([]byte(`{"@context":"https://schema.org","@type":"Product","offers":{"@type":"Offer","price":"100","priceCurrency":"RUB","priceValidUntil":"`+tc.date+`"}}`))
  got:=d.Facts("https://example.org/item");if got.Price!=tc.price||got.ValidUntil!=tc.until{t.Fatal(got,tc)}
 }
}

func TestProductPictureFacts(t *testing.T){
 d:=StructuredDetector{}
 d.Add([]byte(`{"@context":"https://schema.org","@type":"Product","name":"Товар","image":["https://shop.example.org/photo.jpg"]}`))
 got:=d.Facts("https://shop.example.org/item")
 if got.Picture!="https://shop.example.org/photo.jpg"{t.Fatal(got)}
 if ImageURL("http://shop.example.org/photo.jpg","https://shop.example.org/item")!=""||ImageURL("https://tracker.example.org/photo.jpg","https://shop.example.org/item")!=""||ImageURL("https://127.0.0.1/photo.jpg","https://127.0.0.1/item")!=""{t.Fatal("unsafe image")}
}
