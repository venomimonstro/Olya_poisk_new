package crawlpolicy
import("testing";"time")
func TestSuccessfulRefresh(t *testing.T){
 day:=24*time.Hour
 if NextSuccessfulRefresh(0,false,false)!=30*day{t.Fatal("initial")}
 if NextSuccessfulRefresh(10*day,true,true)!=13*day{t.Fatal("unchanged")}
 if NextSuccessfulRefresh(10*day,true,false)!=6*day{t.Fatal("changed")}
 if NextSuccessfulRefresh(120*day,true,true)!=120*day{t.Fatal("maximum")}
 if NextSuccessfulRefresh(day,true,false)!=day{t.Fatal("minimum")}
}
