package htmltext

import(
 "strings"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)
func TestExtractStructured(t *testing.T){
 raw:=[]byte(`<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","sku":"SECRET-SKU","name":"not visible text"}</script></head><body><h1>Товар</h1><p>Описание</p><template><script type="application/ld+json">{"@context":"https://schema.org","@type":"Service"}</script></template><script>ordinary script</script></body></html>`)
 got,e:=Extract(raw,headers(),"https://example.org/item")
 if e!=nil||got.Input.SchemaTypes!=document.SchemaProduct||!strings.HasPrefix(got.Input.EntityKey,"product:")||strings.Contains(got.Input.Body,"SECRET-SKU")||strings.Contains(got.Input.Body,"not visible")||strings.Contains(got.Input.Body,"ordinary script"){t.Fatal(got,e)}
 raw=[]byte(`<body>Page<script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","sku":"A"}</script><meta name="robots" content="noindex"></body>`)
 got,e=Extract(raw,headers(),"https://example.org/");if e!=nil||!got.Restricted{t.Fatal(got,e)}
}
func TestOversizeStructuredBlock(t *testing.T){
 raw:=[]byte(`<body>Page<script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","sku":"A"}</script><script type="application/ld+json">`+strings.Repeat(" ",document.MaxStructuredBlock+1)+"</script></body>")
 got,e:=Extract(raw,headers(),"https://example.org/")
 if e!=nil||got.Input.EntityKey!=""||got.Input.SchemaTypes!=document.SchemaProduct{t.Fatal(got,e)}
}
