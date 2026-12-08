package frontierhint

import(
 "context"
 "errors"
 "sync"
 "sync/atomic"
 "testing"
 "time"
)
func TestConcurrentEmptyPoll(t *testing.T){
 g,e:=NewEmptyGate[int](250*time.Millisecond);if e!=nil{t.Fatal(e)}
 var calls atomic.Int32
 var wg sync.WaitGroup
 start:=make(chan struct{})
 for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();<-start;v,e:=g.Claim(context.Background(),func(context.Context)(*int,error){calls.Add(1);return nil,nil});if e!=nil||v!=nil{t.Error(v,e)}}()}
 close(start);wg.Wait()
 if calls.Load()!=1{t.Fatal(calls.Load())}
 // Force expiry under the same lock; no wall-clock sleep/flaky test.
 g.slot<-struct{}{};g.until=time.Now().Add(-time.Second);<-g.slot
 n:=42
 for i:=0;i<3;i++{v,e:=g.Claim(context.Background(),func(context.Context)(*int,error){calls.Add(1);return &n,nil});if e!=nil||v==nil||*v!=42{t.Fatal(v,e)}}
 if calls.Load()!=4{t.Fatal("successful claim cached")}
}
func TestErrorsAndCancellation(t *testing.T){
 g,e:=NewEmptyGate[int](100*time.Millisecond);if e!=nil{t.Fatal(e)}
 bad:=errors.New("db unavailable")
 for i:=0;i<2;i++{if _,e=g.Claim(context.Background(),func(context.Context)(*int,error){return nil,bad});!errors.Is(e,bad){t.Fatal(e)}}
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 if _,e=g.Claim(ctx,func(context.Context)(*int,error){t.Error("called after cancellation");return nil,nil});!errors.Is(e,context.Canceled){t.Fatal(e)}
 if _,e=NewEmptyGate[int](time.Second);e==nil{t.Fatal("unbounded idle")}
}
