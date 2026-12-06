package fetch
import (
 "context"
 "errors"
 "net/url"
 "testing"
)
func TestGateRequired(t *testing.T){if _,e:=NewClient(nil,nil);e==nil{t.Fatal("missing gate accepted")}}
func TestGateBeforeNetwork(t *testing.T){
 denied:=errors.New("denied")
 c,e:=NewClient(nil,func(context.Context,*url.URL)error{return denied});if e!=nil{t.Fatal(e)}
 if _,e=c.Get(context.Background(),"https://example.com/","","");!errors.Is(e,denied){t.Fatal(e)}
}
func TestPrivateDestination(t *testing.T){
 c,e:=NewClient(nil,func(context.Context,*url.URL)error{return nil});if e!=nil{t.Fatal(e)}
 if _,e=c.Get(context.Background(),"http://127.0.0.1/","","");e==nil{t.Fatal("private address accepted")}
}
