package strictjson

import (
 "strings"
 "testing"
)

func TestAmbiguousObjects(t *testing.T) {
 for _, raw := range []string{
  `null`, `[]`, `{}`, `{"q":"one","q":"two"}`, `{"q":"one","Q":"two"}`,
  `{"q":"one","\u0071":"two"}`, `{"s":1,"ſ":2}`, `{"k":1,"K":2}`,
  `{"q":"one"} {}`, `{"q":"one"} garbage`, `{"x":[{"a":1,"A":2}]}`,
  "{\"q\":\"\xff\"}", `{"x":`+strings.Repeat("[",33)+`0`+strings.Repeat("]",33)+`}`,
 } {
  err := ValidateObject([]byte(raw))
  if raw==`{}` { if err!=nil {t.Fatal(err)};continue }
  if err==nil {t.Fatalf("ambiguous input accepted: %q",raw)}
 }
}

func TestDecodeAndLimits(t *testing.T) {
 type payload struct { Q string `json:"q"` }
 var p payload
 if err:=ReadObject(strings.NewReader(`{"q":"valid"}`),128,&p);err!=nil||p.Q!="valid"{t.Fatal(err,p)}
 for _,raw:=range []string{`{"q":"valid","extra":true}`,`{"q":42}`,`{"q":"valid"}`+strings.Repeat(" ",128)}{
  if err:=ReadObject(strings.NewReader(raw),128,&p);err==nil{t.Fatal("invalid input accepted",raw)}
 }
 if err:=ValidateObject([]byte(`{"a":[{"name":"one"},{"name":"two"}],"b":true}`));err!=nil{t.Fatal(err)}
 if err:=ValidateObject([]byte(`{"a":[`+strings.Repeat("0,",65536)+`0]}`));err==nil{t.Fatal("token budget not enforced")}
}

func FuzzValidateObject(f *testing.F) {
 for _,s:=range []string{`{}`,`{"a":[1,2]}`,`{"a":1,"A":2}`,`null`}{f.Add(s)}
 f.Fuzz(func(t *testing.T,s string){if len(s)>8192{return};_ = ValidateObject([]byte(s))})
}
