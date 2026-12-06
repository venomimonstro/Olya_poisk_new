package crawlrun
import("net/http";"testing";"time";"github.com/venomimonstro/Olya_poisk_new/internal/fetch")
func TestCacheLifetime(t *testing.T){
 for _,tc:=range []struct{status int;control,age string;want time.Duration}{
 {200,"","",15*time.Minute},{404,"","",5*time.Minute},{503,"","",0},
 {200,"max-age=60","10",50*time.Second},{200,"no-store","",0},{200,"max-age=0","",0},{200,"max-age=bad","",0},{200,"max-age=30","31",0},
 }{
 r:=fetch.Result{Status:tc.status,Header:http.Header{"Cache-Control":{tc.control},"Age":{tc.age}}}
 if got:=cacheLifetime(r);got!=tc.want{t.Fatal(tc,got)}
 }
}
