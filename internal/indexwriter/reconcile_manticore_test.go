package indexwriter

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestInspectResponse(t *testing.T){
 for _,tc:=range []struct{name,raw string;found,fail bool}{
  {"absent",`{"hits":{"hits":[]}}`,false,false},
  {"present",`{"hits":{"hits":[{"_id":42,"_source":{"document_id":5,"revision_digest":"abc","active_hint":1}}]}}`,true,false},
  {"missing array",`{"hits":{}}`,false,true},
  {"timeout",`{"timed_out":true,"hits":{"hits":[]}}`,false,true},
  {"warning",`{"warning":"partial","hits":{"hits":[]}}`,false,true},
  {"wrong ID",`{"hits":{"hits":[{"_id":43,"_source":{}}]}}`,false,true},
  {"missing source",`{"hits":{"hits":[{"_id":42}]}}`,false,true},
  {"duplicates",`{"hits":{"hits":[{"_id":42},{"_id":42}]}}`,false,true},
 }{t.Run(tc.name,func(t *testing.T){
  server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   var body struct{Table string;Query struct{Equals map[string]int64};Limit int}
   u,p,ok:=r.BasicAuth();if r.URL.Path!="/search"||!ok||u!="reader"||p!="fixture"||json.NewDecoder(r.Body).Decode(&body)!=nil||body.Table!="oly_web"||len(body.Query.Equals)!=1||body.Query.Equals["id"]!=42||body.Limit!=2{t.Error("unexpected inspection")}
   io.WriteString(w,tc.raw)
  }));defer server.Close()
  m,e:=NewManticore(server.URL,"reader","fixture");if e!=nil{t.Fatal(e)}
  got,e:=m.Inspect(context.Background(),42)
  if (e!=nil)!=tc.fail||got.Found!=tc.found||tc.found&&(got.DocumentID!=5||got.Digest!="abc"||got.Active!=1){t.Fatal(got,e)}
 })}
}
func TestDeleteReadback(t *testing.T){
 for _,tc:=range []struct{name,ack,readback string;calls int;fail bool}{
  {"success",`{"table":"oly_web","id":42,"result":"deleted"}`,`{"hits":{"hits":[]}}`,2,false},
  {"already absent",`{"table":"oly_web","id":42,"result":"not_found"}`,`{"hits":{"hits":[]}}`,2,false},
  {"wrong ack",`{"table":"oly_web","id":43,"result":"deleted"}`,``,1,true},
  {"still present",`{"table":"oly_web","id":42,"result":"deleted"}`,`{"hits":{"hits":[{"_id":42,"_source":{}}]}}`,2,true},
  {"ambiguous readback",`{"table":"oly_web","id":42,"result":"deleted"}`,`{"hits":{}}`,2,true},
 }{t.Run(tc.name,func(t *testing.T){
  calls:=0;server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   calls++;if calls==1{
    var body map[string]any
    if r.URL.Path!="/delete"||json.NewDecoder(r.Body).Decode(&body)!=nil||len(body)!=2||body["table"]!="oly_web"||body["id"]!=float64(42){t.Error("not exact-ID deletion")};io.WriteString(w,tc.ack);return
   }
   if r.URL.Path!="/search"{t.Error("missing readback")};io.WriteString(w,tc.readback)
  }));defer server.Close()
  m,e:=NewManticore(server.URL,"writer","fixture");if e!=nil{t.Fatal(e)}
  e=m.DeleteVerified(context.Background(),42);if (e!=nil)!=tc.fail||calls!=tc.calls{t.Fatal(e,calls)}
 })}
}
