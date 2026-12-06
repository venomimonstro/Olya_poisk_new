package publication
import("context";"errors";"testing";"time")
type fakeSource struct{head int64; entries map[int64]int64; events []Event; err error}
func(f *fakeSource)Snapshot(context.Context,int)(int64,map[int64]int64,error){return f.head,f.entries,f.err}
func(f *fakeSource)Events(context.Context,int64,int)(int64,[]Event,error){return f.head,f.events,f.err}
func TestSynchronization(t *testing.T){
 r,_:=New(10);f:=&fakeSource{head:1,entries:map[int64]int64{1:10}};s,_:=NewSynchronizer(r,f);ctx:=context.Background()
 if e:=s.Step(ctx);e!=nil||!r.Allowed(1,10){t.Fatal(e)}
 f.head=3;f.events=[]Event{{2,1,0},{3,2,20}}
 if e:=s.Step(ctx);e!=nil||r.Allowed(1,10)||!r.Allowed(2,20){t.Fatal(e)}
 f.head=5;f.events=[]Event{{5,2,0}};f.entries=map[int64]int64{3:30}
 if e:=s.Step(ctx);e!=nil||r.Allowed(2,20)||!r.Allowed(3,30){t.Fatal(e)}
 f.head=4;f.events=nil;if e:=s.Step(ctx);e==nil||r.Allowed(3,30){t.Fatal("rollback accepted")}
}
func TestSourceFailureDoesNotRenew(t *testing.T){
 r,_:=New(10);r.Replace(1,map[int64]int64{1:10},time.Now());observed:=r.observed
 f:=&fakeSource{err:errors.New("offline")};s,_:=NewSynchronizer(r,f)
 if e:=s.Step(context.Background());e==nil||!r.observed.Equal(observed){t.Fatal("renewed on failure")}
 r.mu.Lock();r.observed=time.Now().Add(-SnapshotTTL);r.mu.Unlock()
 if r.Allowed(1,10){t.Fatal("expired registry")}
}
