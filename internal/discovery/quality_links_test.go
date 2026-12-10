package discovery
import "testing"
func TestNoisePaths(t *testing.T){
 base:="https://example.org/"
 for _,path:=range []string{"wp-json/posts","feed/","account/","assets/app.json","backup.sql","print/article","wp-content/uploads/image.avif"}{if PageCandidate(base,base+path)!=""{t.Fatal(path)}}
 if PageCandidate(base,base+"cars/bmw-x5")!=base+"cars/bmw-x5"{t.Fatal("valid content blocked")}
}
