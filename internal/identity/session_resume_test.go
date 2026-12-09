package identity

import (
 "context"
 "errors"
 "testing"
)

func TestResumeSession(t *testing.T){
 token,_,e:=NewSession();if e!=nil{t.Fatal(e)}
 outage:=errors.New("database down")
 for _,tc:=range []struct{token,account string;backend error;clear,fail,called bool}{
  {token,"account",nil,false,false,true},
  {token,"",ErrDenied,true,false,true},
  {token,"",outage,false,true,true},
  {token,"",nil,false,true,true},
  {"invalid","",nil,true,false,false},
 }{
  called:=false
  account,clear,e:=resumeSession(context.Background(),tc.token,func(ctx context.Context,s string)(string,error){called=true;if s!=tc.token{t.Fatal("token changed")};if _,ok:=ctx.Deadline();!ok{t.Fatal("unbounded auth")};return tc.account,tc.backend})
  if account!=tc.account||clear!=tc.clear||(e!=nil)!=tc.fail||called!=tc.called{t.Fatal(tc,account,clear,e,called)}
 }
}
