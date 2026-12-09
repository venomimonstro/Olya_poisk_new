package sourceadmin

import (
 "context"
 "errors"
 "io"
 "net/http"
 "strings"
 "testing"
)

type statusTransport func(*http.Request)(*http.Response,error)
func(f statusTransport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestSearchPolicyReady(t *testing.T){
 for _,status:=range []int{204,200,301,503}{
  calls:=0
  transport:=statusTransport(func(r *http.Request)(*http.Response,error){calls++;if r.URL.String()!="http://127.0.0.1:8080/readyz"||r.Header.Get("Authorization")!=""{t.Fatal(r.URL)};if _,ok:=r.Context().Deadline();!ok{t.Fatal("no deadline")};return &http.Response{StatusCode:status,Header:http.Header{"Location":{"http://example.org/"}},Body:io.NopCloser(strings.NewReader(""))},nil})
  if got:=searchPolicyReady(context.Background(),transport);got!=(status==204)||calls!=1{t.Fatal(status,got,calls)}
 }
 if searchPolicyReady(context.Background(),statusTransport(func(*http.Request)(*http.Response,error){return nil,errors.New("unavailable")})){t.Fatal("outage reported ready")}
}
