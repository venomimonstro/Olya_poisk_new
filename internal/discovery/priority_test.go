package discovery
import("testing";"strings")
func TestContentDiscoveryPriority(t *testing.T){
 base:="https://example.org/"
 got:=Select(base,[]string{base+"privacy",base+"contacts",base+"about",base+"cars/bmw-x5",base+"models/toyota-camry",base+"articles/engine-review"})
 if len(got)!=4{t.Fatal(got)}
 for _,v:=range got[:3]{if !strings.Contains(v,"cars/")&&!strings.Contains(v,"models/")&&!strings.Contains(v,"articles/"){t.Fatal(got)}}
}
