package servicerun

import (
 "context"
 "errors"
 "testing"
 "time"
)

func TestUnexpectedExit(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 stopped:=make(chan struct{})
 e:=together(ctx,func(context.Context)error{return nil},func(c context.Context)error{<-c.Done();close(stopped);return nil})
 if !errors.Is(e,errUnexpectedServiceExit){t.Fatal(e)}
 select{case <-stopped:default:t.Fatal("peer leaked")}
}
func TestExpectedShutdown(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 if e:=together(ctx,func(c context.Context)error{<-c.Done();return nil});e!=nil{t.Fatal(e)}
}
func TestServiceErrorsAndValidation(t *testing.T){
 sentinel:=errors.New("failure")
 if e:=together(context.Background(),func(context.Context)error{return sentinel});!errors.Is(e,sentinel){t.Fatal(e)}
 if e:=together(context.Background());e==nil{t.Fatal("empty group")}
 if e:=together(context.Background(),nil);e==nil{t.Fatal("nil service")}
}
