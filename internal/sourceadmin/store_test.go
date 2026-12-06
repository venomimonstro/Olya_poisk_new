package sourceadmin

import "testing"

func TestOriginAndReason(t *testing.T){
 for raw,want:=range map[string]string{"HTTPS://EXAMPLE.COM/":"https://example.com","http://example.org":"http://example.org"}{
  got,e:=NormalizeOrigin(raw);if e!=nil||got!=want{t.Fatal(raw,got,e)}
 }
 for _,raw:=range []string{"https://example.org/path","https://example.org/?q=x","https://user@example.org","http://127.0.0.1","http://intranet","https://x.internal","https://x.local","https://x.example"}{
  if _,e:=NormalizeOrigin(raw);e==nil{t.Fatal("unexpected valid origin",raw)}
 }
 if !validReason("Reviewed reuse rights, ticket 42")||validReason("")||validReason("line\nbreak"){t.Fatal("reason validation")}
}
