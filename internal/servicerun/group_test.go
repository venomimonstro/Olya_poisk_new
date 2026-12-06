package servicerun

import("context";"errors";"testing";"time")

func TestGroupCancelsPeers(t *testing.T){
 sentinel:=errors.New("startup error")
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 stopped:=make(chan struct{})
 err:=together(ctx,func(context.Context)error{return sentinel},func(c context.Context)error{<-c.Done();close(stopped);return nil})
 if !errors.Is(err,sentinel){t.Fatal(err)}
 select{case <-stopped:default:t.Fatal("detached peer")}
}
func TestInvalidDataLoops(t *testing.T){
 if e:=(DataLoops{}).Run(context.Background());e==nil{t.Fatal("missing loops")}
}
