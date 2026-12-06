package publication
import("testing";"time")
func TestRegistry(t *testing.T){
 r,e:=New(2);if e!=nil{t.Fatal(e)}
 if r.Allowed(1,1){t.Fatal("empty registry allowed")}
 if e=r.Replace(4,map[int64]int64{1:10},time.Now());e!=nil{t.Fatal(e)}
 if !r.Allowed(1,10)||r.Allowed(1,9){t.Fatal("revision check")}
 if e=r.Apply(Event{5,1,11});e!=nil{t.Fatal(e)}
 if r.Allowed(1,10)||!r.Allowed(1,11){t.Fatal("stale revision")}
 if e=r.Apply(Event{6,1,0});e!=nil||r.Allowed(1,11){t.Fatal("revocation",e)}
 if e=r.Apply(Event{8,2,20});e==nil{t.Fatal("gap accepted")}
 if r.Allowed(2,20){t.Fatal("gap allowed")}
 if e=r.Replace(6,map[int64]int64{},time.Now().Add(-SnapshotTTL));e==nil{t.Fatal("stale snapshot")}
}
func TestRegistryCapacityAndClock(t *testing.T){
 r,_:=New(1)
 if e:=r.Replace(1,map[int64]int64{1:1},time.Now());e!=nil{t.Fatal(e)}
 if e:=r.Apply(Event{2,2,2});e==nil||r.Allowed(1,1){t.Fatal("capacity fail closed")}
 if e:=r.Replace(2,map[int64]int64{1:1},time.Now());e!=nil{t.Fatal(e)}
 if e:=r.Confirm(3,time.Now());e==nil||r.Allowed(1,1){t.Fatal("clock gap")}
}
