package fetch

import("net/http";"testing")
func TestStrongETag(t *testing.T){
 for _,v:=range []string{`"abc"`,`""`,`"a,b"`}{if !StrongETag(v){t.Fatal(v)}}
 for _,v:=range []string{"", "*",`W/"abc"`,`"a", "b"`,`"a b"`,"\"x\r\n\"",`"a"b"`}{if StrongETag(v){t.Fatal(v)}}
}
func TestResponseETag(t *testing.T){
 for _,tc:=range []struct{vary,cache string;ok bool}{{"","",true},{"Accept-Encoding","max-age=30",true},{"Cookie","",false},{"*","",false},{"","private, no-store",false}}{
  h:=make(http.Header);h.Set("ETag",`"abc"`);if tc.vary!=""{h.Set("Vary",tc.vary)};if tc.cache!=""{h.Set("Cache-Control",tc.cache)}
  if (ResponseETag(h)!="")!=tc.ok{t.Fatal(tc)}
  h.Add("ETag",`"def"`);if ResponseETag(h)!=""{t.Fatal("ambiguous tag")}
 }
}
