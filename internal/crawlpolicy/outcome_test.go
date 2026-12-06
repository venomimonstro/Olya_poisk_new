package crawlpolicy
import("testing";"time")
func TestObservationPlan(t *testing.T){
 for _,kind:=range []string{"denied","restricted","missing","gone"}{
  p,e:=PlanObservation(kind,1);if e!=nil||!p.Hide||p.Retry||p.Delay<=0{t.Fatal(kind,p,e)}
 }
 for _,kind:=range []string{"retry","not_modified"}{
  p,e:=PlanObservation(kind,5);if e!=nil||p.Hide||!p.Retry||p.Delay!=4*time.Hour{t.Fatal(kind,p,e)}
 }
 if _,e:=PlanObservation("candidate",1);e==nil{t.Fatal("candidate bypass")}
 if _,e:=PlanObservation("gone",0);e==nil{t.Fatal("bad attempt")}
}
func TestBudgetDeferral(t *testing.T){
 p,e:=PlanObservation("budget_deferred",5)
 if e!=nil||p.Hide||!p.Retry||p.Delay!=time.Hour{t.Fatal(p,e)}
}
