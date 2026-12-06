package commercial
import("strings";"testing")
func TestToken(t *testing.T){
 k,raw,e:=Generate();if e!=nil{t.Fatal(e)}
 parsed,e:=Parse(raw);if e!=nil||parsed!=k{t.Fatal(e)}
 for _,bad:=range []string{"",raw+"x",strings.ToUpper(raw),raw[:len(raw)-1]+"!"}{if _,e:=Parse(bad);e==nil{t.Fatal("invalid token")}}
}
