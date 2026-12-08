package wordstat

import (
 "context"
 "testing"
 "time"
)

func TestObserverBound(t *testing.T){
 o:=NewObserver(func(context.Context,string){t.Fatal("unexpected inline write")})
 for i:=0;i<100;i++{o.Observe(context.Background(),"Тест")}
 o.Observe(context.Background(),"user@example.org")
 if len(o.pending)!=64||o.Dropped()!=36{t.Fatal(len(o.pending),o.Dropped())}
 if got:=<-o.pending;got!="тест"{t.Fatal(got)}
}

func TestObserverCancellation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 entered:=make(chan string,1);done:=make(chan error,1)
 o:=NewObserver(func(ctx context.Context,p string){entered<-p;<-ctx.Done()})
 o.Observe(ctx,"Тест")
 go func(){done<-o.Run(ctx)}()
 select{case p:=<-entered:if p!="тест"{t.Fatal(p)};case <-time.After(time.Second):t.Fatal("worker not started")}
 cancel()
 select{case e:=<-done:if e!=nil{t.Fatal(e)};case <-time.After(time.Second):t.Fatal("worker not stopped")}
}
