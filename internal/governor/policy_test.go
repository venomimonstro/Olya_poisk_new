package governor

import("math";"testing";"time")

func TestGovernorSafety(t *testing.T){
 now:=time.Unix(1800000000,0)
 good:=Sample{Valid:true,CPU:.2,Memory:.4,IO:.01,DiskFree:.5,SearchP95MS:200,FreeBytes:8<<30}
 g:=State{}
 step:=func(s Sample){now=now.Add(5*time.Second);s.At=now;g=Decide(g,s,4,now)}
 for i:=0;i<12;i++{step(good)}
 if g.Limit!=4{t.Fatal(g)}
 bad:=good;bad.CPU=.95;step(bad);if g.Limit!=2{t.Fatal(g)}
 bad=good;bad.FreeBytes=1<<30;step(bad);if g.Limit!=0||g.Reason!="disk_reserve"{t.Fatal(g)}
 for i:=0;i<2;i++{step(good)};if g.Limit!=0{t.Fatal(g)}
 step(good);if g.Limit!=1{t.Fatal(g)}
 bad=good;bad.SearchError=.1;step(bad);if g.Limit!=0{t.Fatal(g)}
 bad=good;bad.Memory=math.NaN();step(bad);if g.Reason!="invalid_sample"{t.Fatal(g)}
 good.At=now.Add(-time.Minute);g=Decide(State{Limit:4},good,4,now);if g.Limit!=0{t.Fatal(g)}
 good.At=now;g=Decide(State{Limit:4,Last:now},good,4,now);if g.Limit!=0{t.Fatal(g)}
}
