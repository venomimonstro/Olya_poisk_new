package servicerun

import("context";"errors";"testing";"time")

func TestLoopFailureRecovery(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 calls:=0
 l,e:=NewLoop(Config{10*time.Millisecond,10*time.Millisecond,100*time.Millisecond,40*time.Millisecond},func(context.Context)(bool,error){
  calls++
  switch calls{case 1,2:return false,errors.New("offline");case 3:return true,nil;default:cancel();return false,nil}
 })
 if e!=nil{t.Fatal(e)}
 if e=l.Run(ctx);e!=nil{t.Fatal(e)}
 s:=l.State();if calls!=4||s.Running||s.Attempts!=3||s.Failures!=2||s.ConsecutiveFailures!=0||s.LastSuccess.IsZero(){t.Fatal(calls,s)}
}
func TestLoopDeadlineAndInvalidConfig(t *testing.T){
 if _,e:=NewLoop(Config{},nil);e==nil{t.Fatal("invalid configuration")}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 l,e:=NewLoop(Config{10*time.Millisecond,10*time.Millisecond,10*time.Millisecond,20*time.Millisecond},func(c context.Context)(bool,error){<-c.Done();return false,nil})
 if e!=nil{t.Fatal(e)}
 done:=make(chan error,1);go func(){done<-l.Run(ctx)}()
 deadline:=time.After(time.Second)
 tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
 for l.State().Failures==0{select{case <-deadline:t.Fatal("deadline not recorded");case <-tick.C:}}
 if e=l.Run(ctx);e==nil{t.Fatal("duplicate loop accepted")}
 cancel()
 select{case e:=<-done:if e!=nil{t.Fatal(e)};case <-deadline:t.Fatal("shutdown timeout")}
}
