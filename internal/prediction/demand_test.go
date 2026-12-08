package prediction
import("fmt";"testing";"time")
func TestDemandScopeExpiry(t *testing.T){
 now:=time.Unix(1800000000,0).UTC()
 raw:=fmt.Sprintf(`[{"origin":"https://example.org","kind":"article","weight":60,"expires_at":%q}]`,now.Add(Day).Format(time.RFC3339))
 d,e:=ParseDemand(raw,now);if e!=nil||d.Weight("https://example.org","article",now)!=60||d.Weight("https://example.org","product",now)!=0||d.Weight("http://example.org","article",now)!=0||d.Weight("https://example.org","article",now.Add(Day))!=0{t.Fatal(d,e)}
 for _,bad:=range []string{"null",`[{"origin":"https://example.org","kind":"article","weight":101,"expires_at":"2099-01-01T00:00:00Z"}]`,`[{"query":"private"}]`}{if _,e=ParseDemand(bad,now);e==nil{t.Fatal(bad)}}
}
