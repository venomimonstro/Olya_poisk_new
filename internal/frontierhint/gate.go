// Package frontierhint contains bounded process-local scheduling hints.
// A hint never grants authority or suppresses a durable job indefinitely.
package frontierhint

import (
 "context"
 "errors"
 "time"
)

// EmptyGate coalesces concurrent empty queue polls. Successful claims and
// database errors are never cached. The caller still owns the durable lease.
// No background goroutines, timer heap, or buffered jobs are retained.
type EmptyGate[T any] struct {
 slot chan struct{}
 until time.Time
 quiet time.Duration
}
func NewEmptyGate[T any](quiet time.Duration)(*EmptyGate[T],error){
 if quiet<10*time.Millisecond||quiet>250*time.Millisecond{return nil,errors.New("invalid idle poll interval")}
 return &EmptyGate[T]{slot:make(chan struct{},1),quiet:quiet},nil
}
func(g *EmptyGate[T]) Claim(ctx context.Context,claim func(context.Context)(*T,error))(*T,error){
 if g==nil||claim==nil{return nil,errors.New("missing claim gate")}
 select{case g.slot<-struct{}{}:defer func(){<-g.slot}();case <-ctx.Done():return nil,ctx.Err()}
 if e:=ctx.Err();e!=nil{return nil,e}
 if time.Now().Before(g.until){return nil,nil}
 result,e:=claim(ctx)
 // Even if the context expired, return a successfully issued lease to
 // the caller. The existing worker/recovery path owns its expiry.
 if e==nil&&result==nil&&ctx.Err()==nil{g.until=time.Now().Add(g.quiet)}else{g.until=time.Time{}}
 return result,e
}
