package frontier
import("testing";"time")
func TestProgressiveSitemapDelay(t *testing.T){
 for _,v:=range []struct{more bool; inserted,offered int; want time.Duration}{
 {true,32,32,time.Hour},{true,0,32,7*24*time.Hour},{true,10,32,7*24*time.Hour},
 {false,32,32,7*24*time.Hour},{true,0,0,7*24*time.Hour},
 }{if got:=progressiveSitemapDelay(v.more,v.inserted,v.offered);got!=v.want{t.Fatal(v,got)}}
}
