package webmaster
import("context";"testing";"time")
type dnsFunc func(context.Context,string)([]string,error)
func(f dnsFunc)LookupTXT(c context.Context,n string)([]string,error){return f(c,n)}
type fileFunc func(context.Context,string)(string,int,[]byte,error)
func(f fileFunc)GetProof(c context.Context,n string)(string,int,[]byte,error){return f(c,n)}
func TestDNSProof(t *testing.T){
 s,e:=ParseScope("https://Shop.Example.org/");if e!=nil||s.Host!="shop.example.org"{t.Fatal(s,e)}
 c,token,e:=NewChallenge(s,DNS,time.Now());if e!=nil{t.Fatal(e)}
 r:=dnsFunc(func(_ context.Context,n string)([]string,error){if n!="_oly-verify.shop.example.org"{t.Fatal(n)};return []string{"unrelated",token},nil})
 if e=c.VerifyDNS(context.Background(),r);e!=nil{t.Fatal(e)}
 c.ExpiresAt=time.Now().Add(-time.Second);if e=c.VerifyDNS(context.Background(),r);e==nil{t.Fatal("expired")}
}
func TestFileScope(t *testing.T){
 for _,raw:=range []string{"http://example.org/","https://example.org/a","https://example.org/?x=1","https://127.0.0.1/","https://example.org/#x"}{if _,e:=ParseScope(raw);e==nil{t.Fatal(raw)}}
 s,_:=ParseScope("https://example.org/");c,token,_:=NewChallenge(s,File,time.Now())
 g:=fileFunc(func(_ context.Context,n string)(string,int,[]byte,error){return n,200,[]byte(token+"\n"),nil})
 if e:=c.VerifyFile(context.Background(),g);e!=nil{t.Fatal(e)}
 bad:=fileFunc(func(_ context.Context,n string)(string,int,[]byte,error){return "https://other.example"+FilePath,200,[]byte(token),nil})
 if e:=c.VerifyFile(context.Background(),bad);e==nil{t.Fatal("cross origin proof")}
}
