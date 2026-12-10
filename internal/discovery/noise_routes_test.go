package discovery
import "testing"
func TestDuplicateListingRoutes(t *testing.T){
 base:="https://example.org/"
 for _,p:=range []string{"tags/bmw","author/editor","archive/2020","cars/bmw/amp","print-version/123"}{if PageCandidate(base,base+p)!=""{t.Fatal(p)}}
 for _,p:=range []string{"cars/bmw-x5","contacts","catalog/123"}{if PageCandidate(base,base+p)==""{t.Fatal(p)}}
}
