package discovery
import("testing")
func TestAutomaticRouteTraps(t *testing.T){
 base:="https://example.org/"
 for _,path:=range []string{"a/a/a","a/b/a/b","a/%2f/b","a/../b","a;jsessionid=token","a//b"}{if v:=PageCandidate(base,base+path);v!=""{t.Fatal(path,v)}}
 for _,path:=range []string{"product/2026/12345","news/2026/12/08","catalog/brand/model","a/a/b"}{if v:=PageCandidate(base,base+path);v!=base+path{t.Fatal(path,v)}}
}
