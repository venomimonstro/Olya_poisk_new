package frontier

import (
 "context"
 "testing"
)

func TestBatchRejectsInvalidInput(t *testing.T){
 s:=Store{}
 for _,n:=range []int{-1,0,17,1000}{
  if got,e:=s.RequeueBatch(context.Background(),n);e==nil||got!=0{t.Fatal(n,got,e)}
 }
 if got,e:=s.RequeueBatch(context.Background(),16);e==nil||got!=0{t.Fatal("missing DB accepted")}
 if _,e:=NewClaimStore(s);e==nil{t.Fatal("missing DB accepted")}
 if n,e:=admitPagesBatch(context.Background(),nil,1,"https://example.org",[]string{"https://example.org/a"});e==nil||n!=0{t.Fatal("missing transaction accepted")}
}
