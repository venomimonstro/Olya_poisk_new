package olychat
import "testing"
func TestDomainOrigin(t *testing.T){
 a:=App{Origin:"https://45.144.177.99",AdminOrigin:"https://45.144.177.99:8443"}
 if a.SetPublicDomain("https://aionet.ru")!=nil{t.Fatal("domain")}
 for _,v:=range []struct{host,want string}{{"aionet.ru","https://aionet.ru"},{"45.144.177.99","https://45.144.177.99"},{"aionet.ru:8443",""},{"evil.example",""},{"aionet.ru.evil.example",""},{"",""}}{if got:=a.publicOrigin(v.host);got!=v.want{t.Fatal(v,got)}}
 if a.SetPublicDomain("https://evil.example")==nil{t.Fatal("unreviewed domain")}
}
