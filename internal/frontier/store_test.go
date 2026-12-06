package frontier
import("testing";"github.com/venomimonstro/Olya_poisk_new/internal/crawlrun")
func TestPermitScope(t *testing.T){
 l:=crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/page?x=1"}
 for _,tc:=range []struct{p crawlrun.Purpose;target string;ok bool}{
  {crawlrun.Page,l.URL,true},
  {crawlrun.Robots,"https://example.org/robots.txt",true},
  {crawlrun.Page,"https://example.org/page",false},
  {crawlrun.Page,"https://other.example/page?x=1",false},
  {crawlrun.Robots,"https://example.org/robots.txt?x=1",false},
  {crawlrun.Page,"https://example.org/robots.txt",false},
 }{o,e:=validTarget(l,tc.p,tc.target);if (e==nil)!=tc.ok||tc.ok&&o!="https://example.org"{t.Fatal(tc,o,e)}}
 l.Token="invalid";if _,e:=validTarget(l,crawlrun.Page,l.URL);e==nil{t.Fatal("invalid token")}
}
func TestPermitReplay(t *testing.T){
 if !permitAvailable(crawlrun.Robots,false,false)||permitAvailable(crawlrun.Page,false,false){t.Fatal("robots must be first")}
 if permitAvailable(crawlrun.Robots,true,false)||!permitAvailable(crawlrun.Page,true,false){t.Fatal("one robots operation only")}
 if permitAvailable(crawlrun.Page,true,true)||permitAvailable(crawlrun.Robots,true,true){t.Fatal("replayed permit")}
 if permitAvailable("unknown",false,false){t.Fatal("unknown operation")}
}
