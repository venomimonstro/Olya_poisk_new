package olychat
import("testing";"strings";"github.com/venomimonstro/Olya_poisk_new/internal/ai")
func TestRub(t *testing.T){for _,tc:=range []struct{s string;n int64}{{"500",500000000},{"0.125",125000},{"1.000001",1000001}}{n,e:=parseRub(tc.s);if e!=nil||n!=tc.n{t.Fatal(tc,n,e)}};for _,s:=range []string{"-1","1e3","0.0000001","1.","","1.2.3"}{if _,e:=parseRub(s);e==nil{t.Fatal(s)}}}
func TestContextPairs(t *testing.T){old:=[]ai.ChatMessage{{Role:"user",Content:strings.Repeat("x",16000)},{Role:"assistant",Content:strings.Repeat("y",16000)},{Role:"user",Content:"a"},{Role:"assistant",Content:"b"}};out:=contextMessages(old,"c");if len(out)!=3||out[0].Content!="a"||out[2].Content!="c"{t.Fatal(out)}}
func TestOrigin(t *testing.T){if !validOrigin("https://192.0.2.1:8443")||validOrigin("http://192.0.2.1")||validOrigin("https://evil.example/path"){t.Fatal("origin")}}
