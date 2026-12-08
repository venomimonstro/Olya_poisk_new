package indexwriter

import(
 "context"
 "errors"
 "testing"
)
type sweepDB struct{states map[int64]string;changed bool;calls int}
func(s *sweepDB)Disposition(_ context.Context,id int64)(string,error){s.calls++;if s.changed&&s.calls>1{return "keep",nil};return s.states[id],nil}
type sweepEngine struct{ids []int64;deleted []int64;fail int64}
func(s *sweepEngine)EnginePage(context.Context,int64,int)([]int64,error){return s.ids,nil}
func(s *sweepEngine)DeleteVerified(_ context.Context,id int64)error{if id==s.fail{return errors.New("failure")};s.deleted=append(s.deleted,id);return nil}
func TestSweepBoundaries(t *testing.T){
 for _,apply:=range []bool{false,true}{
  db:=&sweepDB{states:map[int64]string{1:"keep",2:"orphan",3:"fenced",4:"obsolete"}}
  idx:=&sweepEngine{ids:[]int64{1,2,3,4}}
  r,e:=SweepPage(context.Background(),db,idx,0,4,apply)
  if e!=nil||r.Checked!=4||r.Kept!=1||r.Orphan!=1||r.Fenced!=1||r.Obsolete!=1||r.Removed!=len(idx.deleted)||apply&&r.Removed!=3||!apply&&r.Removed!=0{t.Fatal(r,e)}
 }
 db:=&sweepDB{states:map[int64]string{1:"orphan"},changed:true};idx:=&sweepEngine{ids:[]int64{1}}
 r,e:=SweepPage(context.Background(),db,idx,0,1,true);if e!=nil||r.Changed!=1||r.Removed!=0{t.Fatal(r,e)}
 idx.ids=[]int64{2,1};if r,e=SweepPage(context.Background(),db,idx,0,2,true);e==nil||r.Checked!=0||len(idx.deleted)!=0{t.Fatal(r,e)}
}
type gcMock struct{ids []int64;collected []int64}
func(g *gcMock)Candidates(_ context.Context,after int64,limit int)([]int64,error){var ids []int64;for _,id:=range g.ids{if id>after&&len(ids)<limit{ids=append(ids,id)}};return ids,nil}
func(g *gcMock)Collect(_ context.Context,id int64)(bool,bool,error){g.collected=append(g.collected,id);return true,id==1,nil}
type gcEngine struct{sweepEngine}
func(g *gcEngine)Inspect(context.Context,int64)(IndexState,error){return IndexState{Found:true},nil}
func TestGCFailureAndAudit(t *testing.T){
 for _,apply:=range []bool{false,true}{
  g:=&gcMock{ids:[]int64{1,2}};i:=&gcEngine{sweepEngine{nil,nil,2}}
  r,e:=GCPage(context.Background(),g,i,0,2,apply)
  if apply{if e==nil||r.LastRevision!=1||r.RevisionsRemoved!=1||r.ContentsRemoved!=1||len(g.collected)!=1{t.Fatal(r,e)}}else if e!=nil||r.Checked!=2||len(g.collected)!=0||len(i.deleted)!=0{t.Fatal(r,e)}
 }
}
