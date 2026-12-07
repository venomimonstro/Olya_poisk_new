package document

import "testing"

func TestHeadingProfile(t *testing.T){
 var p HeadingProfile
 if s,e:=p.Encode();s!=""||e!=nil{t.Fatal(s,e)}
 p.Observed=true
 if s,e:=p.Encode();s!="v1:0:0:0:0:0:0:0"||e!=nil{t.Fatal(s,e)}
 for _,level:=range []int{1,3,3,2,6,1,0,7}{p.Add(level)}
 raw,e:=p.Encode();if e!=nil||raw!="v1:2:1:2:0:0:1:2"{t.Fatal(raw,e)}
 got,e:=ParseHeadingProfile(raw);if e!=nil||got.Counts!=p.Counts||got.Skips!=2||!got.Observed{t.Fatal(got,e)}
 for _,raw:=range []string{"v2:0:0:0:0:0:0:0","v1:01:0:0:0:0:0:0","v1:-1:0:0:0:0:0:0","v1:200001:0:0:0:0:0:0","v1:200000:1:0:0:0:0:0","v1:1:0:0:0:0:0:1","v1:0:0:0:0:0:0:1","v1:0:0:0:0:0:0","v1:+1:0:0:0:0:0:0"}{
  t.Run(raw,func(t *testing.T){if _,e:=ParseHeadingProfile(raw);e==nil{t.Fatal("accepted invalid profile")}})
 }
}
