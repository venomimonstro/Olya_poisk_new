package ai
import("context";"io";"net/http";"strings";"testing";"encoding/json")
type chatRoundTripper func(*http.Request)(*http.Response,error)
func(f chatRoundTripper)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestChatProvider(t *testing.T){
 p,e:=NewPolza(strings.Repeat("x",32),"deepseek/deepseek-chat");if e!=nil{t.Fatal(e)}
 p.http.Transport=chatRoundTripper(func(r *http.Request)(*http.Response,error){
  if r.Header.Get("Authorization")!="Bearer "+strings.Repeat("x",32){t.Fatal("authorization")}
  if r.Method=="GET"{
   if r.URL.Path=="/api/v2/balance"{return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{\"available\":\"12.34567890\"}")),Header:make(http.Header)},nil}
   if r.URL.Path!="/api/v1/models"{t.Fatal(r.URL.Path)}
   return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{\"data\":[{\"id\":\"deepseek/deepseek-chat\"}]}")),Header:make(http.Header)},nil
  }
  var v struct{Messages []ChatMessage;Model string}
  if json.NewDecoder(r.Body).Decode(&v)!=nil||v.Model!="deepseek/deepseek-chat"||len(v.Messages)!=2||v.Messages[0].Role!="system"||v.Messages[1].Content!="hello"{t.Fatal(v)}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{\"choices\":[{\"finish_reason\":\"stop\",\"message\":{\"content\":\"hello\"}}],\"usage\":{\"cost_rub\":0.0012345}}")),Header:make(http.Header)},nil
 })
 balance,e:=p.Balance(context.Background());if e!=nil||balance!="12.34567890"{t.Fatal(balance,e)}
 models,e:=p.Models(context.Background());if e!=nil||len(models)!=1{t.Fatal(models,e)}
 got,e:=p.ChatComplete(context.Background(),"system",[]ChatMessage{{Role:"user",Content:"hello"}});if e!=nil||got.CostMicro!=1235||got.Text!="hello"{t.Fatal(got,e)}
 if _,e=p.ChatComplete(context.Background(),"system",[]ChatMessage{{Role:"assistant",Content:"bad"}});e==nil{t.Fatal("bad role accepted")}
}
