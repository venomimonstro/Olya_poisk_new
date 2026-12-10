package websearch
import("context";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
type productStub func(context.Context,string,string,int)([]search.ProductCard,error)
func(s productStub)Find(c context.Context,q,r string,n int)([]search.ProductCard,error){return s(c,q,r,n)}
func TestProductVertical(t *testing.T){
 h,_:=New(stub(func(context.Context,string)([]search.Hit,error){return []search.Hit{{URL:"https://example.org/article",Title:"Organic"}},nil}))
 h.SetProducts(productStub(func(_ context.Context,q,r string,n int)([]search.ProductCard,error){return []search.ProductCard{{Hit:search.Hit{Host:"shop.example",URL:"https://shop.example/bmw",Title:"BMW X5"},Price:"1234567",Currency:"RUB"}},nil}))
 for _,tc:=range []struct{path,expected string;strip bool}{{"/search?q=bmw+x5","BMW X5",true},{"/search?type=products&q=bmw+x5","BMW X5",false},{"/search?type=products","Введите название товара",false}}{
  w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",tc.path,nil));body:=w.Body.String()
  if w.Code!=200||!strings.Contains(body,tc.expected)||strings.Contains(body,"class=\"product-strip\"")!=tc.strip{t.Fatal(tc,w.Code,body)}
 }
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=как+выбрать+авто",nil))
 if strings.Contains(w.Body.String(),"class=\"product-strip\""){t.Fatal("information query has merchant strip")}
}
