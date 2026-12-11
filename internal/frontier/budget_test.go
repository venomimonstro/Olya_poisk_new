package frontier
import "testing"
func TestOrdinaryBudgetReserve(t *testing.T){
 for _,v:=range []struct{total,reserve,used,want int}{
 {100000,5000,0,95000},{100000,5000,2000,97000},{100000,5000,5000,100000},{100000,5000,6000,100000},{40000,0,900,40000},{10,11,0,0},
 }{if got:=ordinaryBudgetLimit(v.total,v.reserve,v.used);got!=v.want{t.Fatal(v,got)}}
}
