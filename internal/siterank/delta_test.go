package siterank

import (
 "context"
 "math"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func sampleGraph()([]Site,[]Edge){
 sites:=make([]Site,40);edges:=make([]Edge,0,80)
 for i:=range sites{
  id:=int64(i+1);sites[i]=Site{id,10+i}
  edges=append(edges,Edge{id,int64((i+1)%40+1)},Edge{id,int64((i+3)%40+1)})
 }
 return sites,edges
}
func TestIncrementalReferenceAndDelta(t *testing.T){
 ctx:=context.Background();sites,edges:=sampleGraph();at:=time.Unix(1800000000,0)
 first,c,st,e:=Incremental(ctx,sites,edges,1,at,nil,false)
 if e!=nil||!first.Converged||!c.valid()||st.Mode!="full_reset"{t.Fatal(st,e)}
 // Only one adjacency changes, with the same publication version.
 changed:=append([]Edge(nil),edges...);changed[1]=Edge{1,12}
 got,next,st,e:=Incremental(ctx,sites,changed,1,at.Add(time.Minute),c,true)
 if e!=nil||!got.Converged||!next.valid()||st.ChangedRows!=1||st.AddedEdges!=1||st.RemovedEdges!=1||!st.ReferenceChecked{t.Fatal(st,e)}
 ref,e:=Calculate(ctx,sites,changed);if e!=nil||!ref.Converged{t.Fatal(e)}
 sum,l1:=0.0,0.0
 for i,v:=range got.Scores{sum+=v.PageRank;l1+=math.Abs(v.PageRank-ref.Scores[i].PageRank);if math.Abs(v.EffectiveAuthority-ref.Scores[i].EffectiveAuthority)>.020000001{t.Fatal("authority deviation")}}
 if math.Abs(sum-1)>1e-8||l1>2e-7{t.Fatal(sum,l1)}
 // Metadata-only updates must recompute confidence without new edges.
 sites[0].ObservedPages=0
 got,next,st,e=Incremental(ctx,sites,changed,2,at.Add(2*time.Minute),next,false)
 if e!=nil||st.Mode!="unchanged_graph"||got.Scores[0].Confidence!=0||got.Scores[0].EffectiveAuthority!=.5{t.Fatal(st,e)}
 next.Runs=7
 _,next,st,e=Incremental(ctx,sites,changed,2,at.Add(3*time.Minute),next,false)
 if e!=nil||!st.ReferenceChecked||next.Runs!=0{t.Fatal(st,e)}
 if _,_,_,e=Incremental(ctx,sites,changed,1,at.Add(4*time.Minute),next,false);e==nil{t.Fatal("version rollback accepted")}
 if _,_,_,e=Incremental(ctx,sites,changed,2,at,next,false);e==nil{t.Fatal("clock rollback accepted")}
 _,_,st,e=Incremental(ctx,sites,changed,3,at.Add(25*time.Hour),next,false)
 if e!=nil||st.Mode!="full_reset"{t.Fatal(st,e)}
 _,_,st,e=Incremental(ctx,sites,nil,3,at.Add(4*time.Minute),next,false)
 if e!=nil||st.Mode!="full_large_delta"{t.Fatal(st,e)}
}
func TestRankStateRecovery(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 path:=filepath.Join(dir,"state.json")
 s,e:=OpenState(path);if e!=nil{t.Fatal(e)};defer s.Close()
 if other,e:=OpenState(path);e==nil{other.Close();t.Fatal("concurrent writer accepted")}
 if v,e:=s.Load();e!=nil||v!=nil{t.Fatal(v,e)}
 sites,edges:=sampleGraph();_,c,_,e:=Incremental(context.Background(),sites,edges,0,time.Now(),nil,false);if e!=nil{t.Fatal(e)}
 if e=s.Save(c);e!=nil{t.Fatal(e)}
 v,e:=s.Load();if e!=nil||!v.valid()||v.Version!=c.Version||len(v.Targets)!=len(c.Targets){t.Fatal(e)}
 if e=os.WriteFile(path,[]byte("{broken"),0600);e!=nil{t.Fatal(e)}
 if v,e=s.Load();e!=nil||v!=nil{t.Fatal("invalid hint",v,e)}
 if e=s.Save(c);e!=nil{t.Fatal(e)}
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 if e=os.Symlink(filepath.Join(dir,"absent"),path);e!=nil{t.Fatal(e)}
 if _,e=s.Load();e==nil{t.Fatal("symlink accepted")}
 if e=s.Save(c);e==nil{t.Fatal("symlink overwritten")}
}
func TestInvalidCheckpointAndCancel(t *testing.T){
 sites,edges:=sampleGraph();ctx:=context.Background();at:=time.Now()
 _,c,_,e:=Incremental(ctx,sites,edges,1,at,nil,false);if e!=nil{t.Fatal(e)}
 c.Offsets[1]=^uint32(0)
 if c.valid(){t.Fatal("invalid offset")}
 _,_,st,e:=Incremental(ctx,sites,edges,2,at.Add(time.Minute),c,false)
 if e!=nil||st.Mode!="full_reset"{t.Fatal(st,e)}
 canceled,stop:=context.WithCancel(ctx);stop()
 if _,_,_,e=Incremental(canceled,sites,edges,2,at.Add(time.Minute),nil,false);e==nil{t.Fatal("cancellation ignored")}
}
