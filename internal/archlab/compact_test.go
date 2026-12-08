package archlab

import (
 "math"
 "reflect"
 "testing"
)

func TestPostings(t *testing.T){
 ids:=make([]uint64,100000);for i:=range ids{ids[i]=uint64(i+1)*3}
 enc,e:=EncodePostings(ids);if e!=nil{t.Fatal(e)}
 dec,e:=DecodePostings(enc,len(ids));if e!=nil||!reflect.DeepEqual(ids,dec){t.Fatal("roundtrip",e)}
 t.Logf("synthetic IDs=%d raw bytes=%d encoded bytes=%d",len(ids),8*len(ids),len(enc))
 if _,e=EncodePostings([]uint64{1,1});e==nil{t.Fatal("duplicate")}
 for _,tc:=range []struct{data []byte;n int}{{[]byte{0},1},{[]byte{0x81,0},1},{[]byte{0x80},1},{[]byte{1,2},1},{[]byte{1},2},{[]byte{1},-1}}{
  if _,e=DecodePostings(tc.data,tc.n);e==nil{t.Fatal(tc)}
 }
}
func TestAgreement(t *testing.T){
 a,e:=CompareTopK([]uint64{1,2,3},[]uint64{2,1,4},3);if e!=nil||a.Common!=2||a.ExactPosition!=0{t.Fatal(a,e)}
 if _,e=CompareTopK([]uint64{1,1},nil,3);e==nil{t.Fatal("duplicate")}
 if _,e=CompareTopK(nil,[]uint64{0},1);e==nil{t.Fatal("zero ID")}
 if _,e=CompareTopK(nil,nil,101);e==nil{t.Fatal("window")}
}
func TestGovernor(t *testing.T){
 g:=Governor{Workers:8,Maximum:8};s:=ResourceSample{Valid:true,CPU:.9,Memory:.5,IO:.01,DiskFree:.4,SearchP95MS:200}
 var e error;g,e=g.Step(s);if e!=nil||g.Workers!=4{t.Fatal(g,e)}
 s.CPU=.4
 for i:=0;i<3;i++{g,e=g.Step(s);if e!=nil{t.Fatal(e)}}
 if g.Workers!=5{t.Fatal(g)}
 s.DiskFree=.1;g,e=g.Step(s);if e!=nil||g.Workers!=0{t.Fatal(g,e)}
 s.DiskFree=.4;s.CPU=math.NaN();g,e=g.Step(s);if e!=nil||g.Workers!=0||g.Healthy!=0{t.Fatal(g,e)}
 if _,e=(Governor{Workers:33,Maximum:32}).Step(s);e==nil{t.Fatal("invalid state")}
}
