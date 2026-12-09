package publication

import (
 "testing"
 "time"
)

func TestSnapshotOwnership(t *testing.T){
 r,_:=New(10)
 m:=map[int64]int64{1:10}
 if e:=r.Replace(1,m,time.Now());e!=nil{t.Fatal(e)}
 m[1]=11
 if !r.Allowed(1,10)||r.Allowed(1,11){t.Fatal("external snapshot aliased")}
 if e:=r.replace(2,map[int64]int64{2:20},time.Now(),true);e!=nil{t.Fatal(e)}
 if !r.Allowed(2,20)||r.Allowed(1,10){t.Fatal("owned snapshot not installed")}
 if e:=r.Apply(Event{3,3,30});e!=nil||!r.Allowed(3,30){t.Fatal(e)}
}
func TestInvalidationDiscardsMapAndPreservesFence(t *testing.T){
 r,_:=New(2)
 if e:=r.replace(5,map[int64]int64{1:10},time.Now(),true);e!=nil{t.Fatal(e)}
 if e:=r.Apply(Event{7,2,20});e==nil||r.entries!=nil||r.version!=5||r.Allowed(1,10){t.Fatal("gap did not discard snapshot")}
 if e:=r.replace(4,map[int64]int64{1:10},time.Now(),true);e==nil||r.entries!=nil{t.Fatal("rollback accepted")}
 if e:=r.replace(5,map[int64]int64{0:10},time.Now(),true);e==nil||r.entries!=nil{t.Fatal("invalid entry accepted")}
 if e:=r.replace(5,nil,time.Now(),true);e!=nil{t.Fatal(e)}
 if e:=r.Apply(Event{6,1,10});e!=nil||!r.Allowed(1,10){t.Fatal("nil map",e)}
}
func BenchmarkSnapshotReplace(b *testing.B){
 const n=500000
 entries:=make(map[int64]int64,n)
 for i:=int64(1);i<=n;i++{entries[i]=i+1}
 for _,tc:=range []struct{name string;owned bool}{{"copy",false},{"transfer",true}}{
  b.Run(tc.name,func(b *testing.B){
   r,_:=New(n);b.ReportAllocs();b.ResetTimer()
   for i:=0;i<b.N;i++{
    // The source map is created outside the timed region. The owned path
    // does not mutate it in this read-only benchmark.
    if e:=r.replace(int64(i),entries,time.Now(),tc.owned);e!=nil{b.Fatal(e)}
   }
  })
 }
}
