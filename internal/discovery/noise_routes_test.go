package discovery

import "testing"

func TestDuplicateListingRoutes(t *testing.T){
 base:="https://example.org/"
 for _,p:=range []string{"tags/bmw","author/editor","archive/2020","cars/bmw/amp","print-version/123"}{if PageCandidate(base,base+p)!=""{t.Fatal(p)}}
 for _,p:=range []string{"cars/bmw-x5","contacts","catalog/123"}{if PageCandidate(base,base+p)==""{t.Fatal(p)}}
}
func TestTechnicalRoutePrecision(t *testing.T){
 base:="https://example.org/"
 for _,p:=range []string{"password-reset/token","checkout-success/123","catalog/add-to-cart/1","сброс-пароля","oauth2/callback"}{if PageCandidate(base,base+p)!=""{t.Fatal(p)}}
 for _,p:=range []string{"articles/password-reset-guide","catalog/short-product","services/order-status-consulting","contacts","gallery","delivery","catalog/123"}{if PageCandidate(base,base+p)==""{t.Fatal(p)}}
 if QueuePriority(base+"privacy-policy")>=QueuePriority(base+"catalog/123"){t.Fatal("low-value route priority")}
}
