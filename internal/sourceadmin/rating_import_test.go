package sourceadmin
import "testing"
func TestRatingHostsR36(t *testing.T){
 v,e:=ratingHosts("example.ru\nhttps://www.example.ru/\nexample.su");if e!=nil||len(v)!=2{t.Fatal(v,e)}
 for _,s:=range []string{"example.com","https://example.ru/path","http://evil.ru@foo.ru","sub.example.ru"}{if _,e:=ratingHosts(s);e==nil{t.Fatal(s)}}
}
