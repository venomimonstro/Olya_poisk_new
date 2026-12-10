package crawlpolicy
import("testing";"time")
func TestQualityRecheck(t *testing.T){
 p,e:=PlanObservation("quality_rejected",1)
 if e!=nil||!p.Hide||p.Retry||p.Delay!=7*24*time.Hour{t.Fatal(p,e)}
}
