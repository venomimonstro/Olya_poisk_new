package crawlpolicy
import("testing";"time";"math")
func TestPriority(t *testing.T){
 a:=Signals{Importance:1,Yield:1,Novelty:1}
 b:=a;b.Failure=1
 if Priority(a)<=Priority(b)||Yield(0,0)!=.5{t.Fatal("priority")}
 if math.IsNaN(Priority(Signals{Importance:math.NaN()})){t.Fatal("NaN")}
}
func TestRefresh(t *testing.T){
 day:=24*time.Hour
 if RefreshInterval(10*day,day,30*day,true)!=6*day{t.Fatal("changed")}
 if RefreshInterval(30*day,day,30*day,false)!=30*day{t.Fatal("bound")}
}
