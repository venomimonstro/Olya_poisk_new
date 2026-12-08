package wordstat

import (
 "context"
 "sync/atomic"
)

// Observer queues only normalized phrases in bounded volatile memory.
// A busy analytics store cannot block search; drops are explicitly counted.
// The caller runs Run exactly once as a supervised service.
type Observer struct {
 pending chan string
 write func(context.Context,string)
 dropped atomic.Uint64
}

func NewObserver(write func(context.Context,string)) *Observer {
 if write==nil {return nil}
 return &Observer{pending:make(chan string,64),write:write}
}

func(o *Observer) Observe(ctx context.Context,raw string) {
 if o==nil||ctx.Err()!=nil{return}
 p:=Phrase(raw);if p==""{return}
 select {case o.pending<-p:default:o.dropped.Add(1)}
}

func(o *Observer) Dropped()uint64{return o.dropped.Load()}

func(o *Observer) Run(ctx context.Context) error {
 if o==nil{return nil}
 for {
  if ctx.Err()!=nil{return nil}
  select {
  case <-ctx.Done():return nil
  case p:=<-o.pending:
   if ctx.Err()!=nil{return nil}
   o.write(ctx,p)
  }
 }
}
