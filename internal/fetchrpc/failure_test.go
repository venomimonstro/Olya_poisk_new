package fetchrpc

import (
 "context"
 "errors"
 "net"
 "net/url"
 "testing"
)

func TestFailureClass(t *testing.T){
 for _,v:=range []struct{err error;want string}{
  {&net.DNSError{Err:"no answer",Name:"private.example"},"dns"},
  {context.DeadlineExceeded,"timeout"},
  {&url.Error{Op:"Get",URL:"https://private.example/secret",Err:errors.New("destination denied")},"destination_denied"},
  {ErrRPC,"exact_url_gate"},
  {errors.New("redirect outside exact fetch"),"redirect"},
  {errors.New("unsupported response media type"),"media"},
  {errors.New("body limit exceeded"),"size_limit"},
  {errors.New("unrecognized secret"),"other"},
 }{if got:=failureClass(v.err);got!=v.want{t.Fatal(got,v.want)}}
}
