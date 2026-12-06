package indexwriter

import (
 "context"
 "errors"
 "testing"
)
type idleRepairQueue struct{calls int;n int64;err error}
func(q *idleRepairQueue)Claim(context.Context,string)(*Job,error){return nil,nil}
func(q *idleRepairQueue)Finish(context.Context,Job,bool)error{return errors.New("unexpected finish")}
func(q *idleRepairQueue)Retry(context.Context,Job)error{return errors.New("unexpected retry")}
func(q *idleRepairQueue)RepairMissing(context.Context)(int64,error){q.calls++;return q.n,q.err}
func TestIdleRepair(t *testing.T){
 for _,tc:=range []struct{n int64;err error;worked bool}{{0,nil,false},{3,nil,true},{0,errors.New("offline"),false}}{
  q:=&idleRepairQueue{n:tc.n,err:tc.err};idx:=&testIndex{}
  w:=Worker{Queue:q,Index:idx,Codec:testCodec{}}
  worked,e:=w.Step(context.Background())
  if worked!=tc.worked||!errors.Is(e,tc.err)||q.calls!=1||idx.calls!=0{t.Fatal(worked,e,q.calls,idx.calls)}
 }
}
