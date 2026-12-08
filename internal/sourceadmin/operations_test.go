package sourceadmin

import (
 "strings"
 "testing"
)
func TestParseImport(t *testing.T){
 v,e:=ParseImport(" HTTPS://EXAMPLE.COM/\nhttps://example.com\r\nhttp://example.org\n")
 if e!=nil||len(v)!=2||v[0]!="https://example.com"||v[1]!="http://example.org"{t.Fatalf("normalized import: %v %v",v,e)}
 for _,input:=range []string{"","https://example.com\nhttp://127.0.0.1","https://example.com/a",strings.Repeat("x",65537)}{
  if _,e:=ParseImport(input);e==nil{t.Fatal("invalid import accepted")}
 }
}
