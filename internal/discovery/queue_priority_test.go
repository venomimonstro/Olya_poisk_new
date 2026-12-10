package discovery
import "testing"
func TestQueuePriority(t *testing.T){
 base:="https://example.org/"
 if QueuePriority(base+"catalog/bmw-x5")<=QueuePriority(base+"about"){t.Fatal("content not prioritized")}
 if QueuePriority(base+"kvartiry/novaya-kvartira")<=QueuePriority(base+"privacy"){t.Fatal("property not prioritized")}
 for _,p:=range []string{"catalog/filter/red","catalog/sort/price","personal/orders","basket"}{if PageCandidate(base,base+p)!=""{t.Fatal(p)}}
}
