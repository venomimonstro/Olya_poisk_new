package sourceadmin
import "testing"
func TestSourceFilterR36(t *testing.T){
 if !validSourceFilter("avito.ru","approved")||validSourceFilter("a' OR 1=1","")||validSourceFilter("avito.ru","bad"){t.Fatal("invalid filter contract")}
 if sourceListURL(25,"avito.ru","approved")!="/?after=25&q=avito.ru&status=approved"{t.Fatal("lost filters")}
}
