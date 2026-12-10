package htmltext
import("testing")
func TestExtractFacts(t *testing.T){
 raw:=[]byte(`<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","name":"Товар","offers":{"@type":"Offer","price":"123.45","priceCurrency":"RUB"}}</script></head><body><h1>Товар</h1><p>Описание товара</p></body></html>`)
 got,e:=Extract(raw,headers(),"https://example.org/item")
 if e!=nil||got.Input.Facts.Price!="123.45"||got.Input.Facts.Currency!="RUB"{t.Fatal(got,e)}
}
