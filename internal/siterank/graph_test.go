package siterank
import("context";"math";"testing")
func TestGraph(t *testing.T){
 sites:=[]Site{{3,10},{1,20},{2,20},{4,0}}
 edges:=[]Edge{{1,2},{1,2},{3,2},{2,2}}
 r,e:=Calculate(context.Background(),sites,edges);if e!=nil||!r.Converged||r.UniqueEdges!=2{t.Fatal(r,e)}
 sum:=0.0;for _,s:=range r.Scores{sum+=s.PageRank;if s.EffectiveAuthority<0||s.EffectiveAuthority>1{t.Fatal(s)}}
 if math.Abs(sum-1)>1e-10||r.Scores[1].Inlinks!=2||r.Scores[1].PageRank<=r.Scores[0].PageRank||r.Scores[3].EffectiveAuthority!=.5{t.Fatal(r)}
}
func TestEmptyLinksAndCancellation(t *testing.T){
 r,e:=Calculate(context.Background(),[]Site{{1,1},{2,1}},nil);if e!=nil||r.Scores[0].EffectiveAuthority!=.5||r.Scores[1].LinkPercentile!=.5{t.Fatal(r,e)}
 if _,e:=Calculate(context.Background(),[]Site{{1,1}},[]Edge{{1,2}});e==nil{t.Fatal("unknown edge accepted")}
 c,cancel:=context.WithCancel(context.Background());cancel();if _,e:=Calculate(c,[]Site{{1,1}},nil);e==nil{t.Fatal("cancellation ignored")}
}
