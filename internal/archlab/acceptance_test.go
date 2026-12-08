package archlab

import (
 "crypto/sha256"
 "encoding/binary"
 "math"
 "testing"
 "time"
)

func TestSegmentSeek(t *testing.T){
 ids:=make([]uint64,100000);for i:=range ids{ids[i]=uint64(i+1)*3}
 raw,err:=EncodeSegment(ids);if err!=nil{t.Fatal(err)};s,err:=OpenSegment(raw);if err!=nil{t.Fatal(err)}
 if s.Count()!=len(ids){t.Fatal(s.Count())};raw[0]=0
 for i:=uint64(0);i<=300000;i++{want:=max(uint64(3),((i+2)/3)*3);got,ok:=s.Seek(i);if !ok||got!=want{t.Fatal(i,got,want)}}
 if _,ok:=s.Seek(300001);ok{t.Fatal("past end")};t.Logf("100000 IDs: %d bytes segment vs 800000 fixed-width bytes",len(raw))
 for _,v:=range [][]uint64{nil,{1},{1,math.MaxUint64}}{b,e:=EncodeSegment(v);if e!=nil{t.Fatal(e)};x,e:=OpenSegment(b);if e!=nil||x.Count()!=len(v){t.Fatal(e)}}
 if _,e:=EncodeSegment([]uint64{1,1});e==nil{t.Fatal("duplicate")}
}
func TestSegmentCorruption(t *testing.T){
 ids:=make([]uint64,129);for i:=range ids{ids[i]=uint64(i+1)};raw,_:=EncodeSegment(ids)
 for _,at:=range []int{0,4,8,16,24,len(raw)-33,len(raw)-1}{b:=append([]byte(nil),raw...);b[at]^=1;if _,e:=OpenSegment(b);e==nil{t.Fatal(at)}}
 b:=append([]byte(nil),raw...);binary.LittleEndian.PutUint32(b[16:],1);sum:=sha256.Sum256(b[:len(b)-32]);copy(b[len(b)-32:],sum[:]);if _,e:=OpenSegment(b);e==nil{t.Fatal("valid checksum, invalid offset")}
 for i:=0;i<len(raw);i++{if _,e:=OpenSegment(raw[:i]);e==nil{t.Fatal("truncation",i)}}
}
func TestQuality(t *testing.T){
 grades:=map[uint64]uint8{1:3,2:1,3:0};best,e:=EvaluateQuality([]uint64{1,2},grades,2);if e!=nil||best.NDCG!=1||best.Recall!=1{t.Fatal(best,e)}
 worse,e:=EvaluateQuality([]uint64{3,1},grades,2);if e!=nil||worse.NDCG>=best.NDCG||worse.Recall!=.5{t.Fatal(worse,e)}
 empty,e:=EvaluateQuality(nil,grades,2);if e!=nil||empty!=(Quality{}){t.Fatal(empty,e)}
 for _,ids:=range [][]uint64{{1,1},{0}}{if _,e:=EvaluateQuality(ids,grades,2);e==nil{t.Fatal(ids)}}
 if _,e:=EvaluateQuality(nil,map[uint64]uint8{1:0},2);e==nil{t.Fatal("unjudged")}
}
func TestTimedGovernor(t *testing.T){
 now:=time.Unix(1000,0);g:=TimedGovernor{State:Governor{Workers:4,Maximum:8}};s:=ResourceSample{Valid:true,CPU:.3,Memory:.3,IO:.01,DiskFree:.5,SearchP95MS:100}
 step:=func(at,seen time.Time){var e error;g,e=g.Observe(at,seen,s);if e!=nil{t.Fatal(e)}}
 step(now,now);step(now.Add(time.Second),now);if g.State.Workers!=0{t.Fatal("replay",g)}
 for i:=1;i<=3;i++{at:=now.Add(time.Duration(i)*5*time.Second);step(at,at)};if g.State.Workers!=1{t.Fatal("recovery",g)}
 step(now.Add(40*time.Second),now.Add(20*time.Second));if g.State.Workers!=0{t.Fatal("stale",g)}
 step(now.Add(45*time.Second),now.Add(46*time.Second));if g.State.Workers!=0{t.Fatal("future",g)}
}
