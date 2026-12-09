package identity

import (
 "context"
 "errors"
 "time"
)

// Resume a previously issued session without turning a backend outage into
// a logout. The caller holds the same bounded admission slot as other auth.
func resumeSession(ctx context.Context, token string, authenticate func(context.Context,string)(string,error)) (account string, clear bool, err error) {
 if _,e:=SessionDigest(token);e!=nil{return "",true,nil}
 ctx,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel()
 account,err=authenticate(ctx,token)
 if errors.Is(err,ErrDenied){return "",true,nil}
 if err!=nil{return "",false,err}
 if account==""{return "",false,errors.New("empty authenticated account")}
 return account,false,nil
}
