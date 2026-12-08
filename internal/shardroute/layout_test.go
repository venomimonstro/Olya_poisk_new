package shardroute

import "testing"

func TestMovement(t *testing.T){
 old:=Layout{1,1,[]string{"a","b"}}
 next:=Layout{1,2,[]string{"a","b","c"}}
 ids:=make([]int64,10000);for i:=range ids{ids[i]=int64(i+1)}
 plan,e:=PlanPage(old,next,ids)
 if e!=nil||plan.Checked!=10000||plan.Moved<2500||plan.Moved>4200||plan.Moved!=plan.Counts["c"]{t.Fatal(plan.Moved,e)}
 for _,m:=range plan.Moves{if m.To!="c"{t.Fatal(m)}}
 clone:=old.Clone();clone.Shards[0]="x";if old.Shards[0]!="a"{t.Fatal("shared layout")}
 if _,e=PlanPage(next,old,ids);e==nil{t.Fatal("rollback epoch")}
 if _,e=PlanPage(old,next,[]int64{1,1});e==nil{t.Fatal("duplicate id")}
 if _,e=Parse(`{"version":1,"epoch":1,"shards":["b","a"]}`);e==nil{t.Fatal("unsorted layout")}
}
