package discovery
import("reflect";"testing")
func TestSelect(t *testing.T){
 base:="https://example.org/"
 a:=[]string{"/relative","https://other.example/a","https://example.org/?q=x","https://example.org/a.pdf","https://example.org/admin/x","https://example.org/a","https://example.org/b","https://example.org/c","https://example.org/d","https://example.org/e","https://example.org/a#x"}
 got:=Select(base,a)
 if len(got)!=4{t.Fatal(got)}
 for _,v:=range got{if v!="https://example.org/a"&&v!="https://example.org/b"&&v!="https://example.org/c"&&v!="https://example.org/d"&&v!="https://example.org/e"{t.Fatal(v)}}
 for i,j:=0,len(a)-1;i<j;i,j=i+1,j-1{a[i],a[j]=a[j],a[i]}
 if !reflect.DeepEqual(got,Select(base,a)){t.Fatal("order dependent")}
 if len(Select(base,make([]string,MaxInput+1)))!=0{t.Fatal("unbounded input")}
}
