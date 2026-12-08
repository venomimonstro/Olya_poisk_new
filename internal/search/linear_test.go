package search
import("math";"testing")
func TestLinearModelBounds(t *testing.T){
 m,e:=TrainLinear([]LinearExample{{Better:[4]float64{1,1,0,0},Worse:[4]float64{0,0,0,0}}});if e!=nil||!m.Valid()||linearScore(m,[4]float64{1,1,0,0})<=0{t.Fatal(m,e)}
 if _,e=ParseLinearModel(`{"version":"aionet-ltr-v1","weights":[0,0,0,0,0]}`);e==nil{t.Fatal("extra weights")}
 m.Weights[0]=math.NaN();if m.Valid(){t.Fatal("NaN")}
 if _,e=ParseLinearModel(`{"version":"aionet-ltr-v1","weights":[0.1,0.1,0,0]}`);e==nil{t.Fatal("weight cap")}
}
