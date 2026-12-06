package registry
import "testing"
func TestNormalize(t *testing.T){
 for in,want:=range map[string]string{
  "HTTPS://Example.COM.:443/a%2Fb?z=2&a=1#fragment":"https://example.com/a%2Fb?z=2&a=1",
  "http://example.org:80":"http://example.org/",
  "https://[2001:db8::1]/":"https://[2001:db8::1]/",
  "https://example.org/?id=1&id=2":"https://example.org/?id=1&id=2",
 }{got,e:=Normalize(in);if e!=nil||got!=want{t.Fatalf("%s => %s %v",in,got,e)};again,e:=Normalize(got);if e!=nil||again!=got{t.Fatal("not idempotent")}}
 for _,in:=range []string{"file:///etc/passwd","https://user@example.com","http://example.com:9306","http://a..b","http://a b","http://[fe80::1%25eth0]/","/relative"}{if _,e:=Normalize(in);e==nil{t.Fatalf("accepted %s",in)}}
}
func FuzzNormalize(f *testing.F){f.Add("https://example.org/a?b=1");f.Fuzz(func(t *testing.T,s string){v,e:=Normalize(s);if e==nil{v2,e:=Normalize(v);if e!=nil||v!=v2{t.Fatalf("non-idempotent %q",v)}}})}
