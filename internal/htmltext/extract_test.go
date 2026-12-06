package htmltext
import("net/http";"strings";"testing";"unicode/utf8")
func headers()http.Header{return http.Header{"Content-Type":{"text/html; charset=utf-8"}}}
func TestExtract(t *testing.T){
 raw:=[]byte("<html><head><title>Товар &amp; цена</title><meta name='description' content='Описание'><link rel='canonical' href='/item'></head><body><script>hidden secret</script><style>css</style><p>Описание товара</p><a href='/next'>Далее</a><a href='/ad' rel='nofollow'>Реклама</a></body></html>")
 r,e:=Extract(raw,headers(),"https://example.org/item");if e!=nil{t.Fatal(e)}
 if r.Input.Title!="Товар & цена"||strings.Contains(r.Input.Body,"hidden")||strings.Contains(r.Input.Body,"css")||len(r.Links)!=1||r.Links[0]!="https://example.org/next"||r.Canonical!="https://example.org/item"{t.Fatal(r)}
}
func TestLatePolicy(t *testing.T){
 raw:=[]byte("<body><p>"+strings.Repeat("ё",70000)+"</p><meta name='robots' content='noindex,nofollow'><a href='/x'>x</a></body>")
 r,e:=Extract(raw,headers(),"https://example.org/");if e!=nil||!r.Restricted||!r.NoFollow||len(r.Links)!=0||!utf8.ValidString(r.Input.Body)||len(r.Input.Body)>131072{t.Fatal(e,r.Restricted)}
}
func TestInvalid(t *testing.T){
 for _,raw:=range [][]byte{{0xff},[]byte("<body><script>open"),[]byte("<html><head><meta charset='windows-1251'></head><body>test</body></html>")}{if _,e:=Extract(raw,headers(),"https://example.org/");e==nil{t.Fatal("invalid accepted")}}
}
