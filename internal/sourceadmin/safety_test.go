package sourceadmin

import (
 "reflect"
 "testing"
)
func TestParseBlockedHosts(t *testing.T){
 got,e:=parseBlockedHosts("www.example.org\nEXAMPLE.org\nother.example.org\n")
 if e!=nil||!reflect.DeepEqual(got,[]string{"example.org","other.example.org"}){t.Fatal(got,e)}
 for _,raw:=range []string{"","https://example.org/path","*.example.org","127.0.0.1","example.org/abc","example.org:443","bad..example.org"}{
  if _,e:=parseBlockedHosts(raw);e==nil{t.Fatal("invalid host accepted",raw)}
 }
}
