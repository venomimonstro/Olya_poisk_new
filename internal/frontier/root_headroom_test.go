package frontier
import "testing"
func TestRootHeadroom(t *testing.T){
 for _,v:=range []struct{max,want int}{{250000,1000},{10000,500},{100,5},{19,0},{0,0}}{if got:=rootHeadroom(v.max);got!=v.want{t.Fatal(v,got)}}
}
