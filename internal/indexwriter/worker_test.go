package indexwriter

import (
 "context"
 "crypto/sha256"
 "errors"
 "testing"
)

// Passthrough is a test-only codec, not a production storage format.
type testCodec struct{}
func(testCodec) Encode(b []byte)([]byte,error){return b,nil}
func(testCodec) Decode(b []byte,_ int)([]byte,error){return b,nil}
type testQueue struct{j Job; finished,retried,written bool}
func(q *testQueue) Claim(_ context.Context,token string)(*Job,error){j:=q.j;j.Token=token;return &j,nil}
func(q *testQueue) Finish(_ context.Context,_ Job,written bool)error{q.finished=true;q.written=written;return nil}
func(q *testQueue) Retry(context.Context,Job)error{q.retried=true;return nil}
type testIndex struct{calls int; err error}
func(i *testIndex) WriteVerified(_ context.Context,r Record)error{i.calls++;if r.RevisionID!=3||r.Body!="текст"||r.Host!="example.org"{return errors.New("unexpected record")};return i.err}
func TestWorkerFailureBoundaries(t *testing.T){
 raw:=[]byte("текст");sum:=sha256.Sum256(raw);rev:=sha256.Sum256([]byte("revision"))
 base:=Job{RevisionID:3,DocumentID:2,OriginID:1,URL:"https://example.org/",Frame:raw,RawSize:len(raw),ContentHash:sum[:],RevisionHash:rev[:],Eligible:true}
 for _,tc:=range []struct{name string;stale,corrupt,fail bool;calls int;finish,retry,written bool}{
  {name:"success",calls:1,finish:true,written:true},
  {name:"stale",stale:true,finish:true},
  {name:"corrupt",corrupt:true,retry:true},
  {name:"index failure",fail:true,calls:1,retry:true},
 }{
  t.Run(tc.name,func(t *testing.T){
   j:=base;j.Eligible=!tc.stale;if tc.corrupt{j.Frame=[]byte("corrupt")}
   q:=&testQueue{j:j};idx:=&testIndex{};if tc.fail{idx.err=errors.New("offline")}
   w:=Worker{Queue:q,Index:idx,Codec:testCodec{}}
   did,err:=w.Step(context.Background())
   if !did||(err!=nil)!=(tc.corrupt||tc.fail)||idx.calls!=tc.calls||q.finished!=tc.finish||q.retried!=tc.retry||q.written!=tc.written{t.Fatalf("unexpected result: did=%v err=%v calls=%d queue=%+v",did,err,idx.calls,q)}
  })
 }
}
