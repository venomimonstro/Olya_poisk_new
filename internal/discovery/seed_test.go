package discovery
import("strings";"testing")
func TestReadSeeds(t *testing.T){
 raw:=`{"origin_id":1,"url":"https://example.org/","priority":900}`
 if rows,e:=ReadSeeds(strings.NewReader(raw));e!=nil||len(rows)!=1{t.Fatal(rows,e)}
 for _,bad:=range []string{"",strings.Replace(raw,"900","1001",1),strings.Replace(raw,"https://example.org/","https://example.org/#x",1),strings.Replace(raw,`"priority":900`,`"priority":900,"approve":true`,1),strings.Repeat(raw+"\n",1001)}{if _,e:=ReadSeeds(strings.NewReader(bad));e==nil{t.Fatal("invalid seed accepted")}}
}
