package sourceadmin
import("fmt";"strings";"testing")
func TestMassImportLimit(t *testing.T){
 var b strings.Builder
 for i:=0;i<MaxImportOrigins;i++{fmt.Fprintf(&b,"s%d.example.org\n",i)}
 got,e:=ParseImport(b.String());if e!=nil||len(got)!=MaxImportOrigins{t.Fatal(len(got),e)}
 if _,e=ParseImport(b.String()+"extra.example.org\n");e==nil{t.Fatal("unbounded import")}
 if _,e=ParseImport(b.String()+"127.0.0.1\n");e==nil{t.Fatal("invalid address accepted")}
}
