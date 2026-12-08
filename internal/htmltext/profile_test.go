package htmltext
import("strings";"testing";"net/http")
func TestMainAndLegacyCharset(t *testing.T){
 raw:=[]byte("<body><nav>Navigation</nav><main><p>"+strings.Repeat("Useful document text. ",20)+"</p></main><footer>Footer</footer><meta name='robots' content='nofollow'></body>")
 r,e:=Extract(raw,headers(),"https://example.org/")
 if e!=nil||strings.Contains(r.Input.Body,"Navigation")||strings.Contains(r.Input.Body,"Footer")||!r.NoFollow{t.Fatal(r,e)}
 raw=append([]byte("<body><p>"),[]byte{0xcf,0xf0,0xe8,0xe2,0xe5,0xf2}...);raw=append(raw,[]byte("</p></body>")...)
 r,e=Extract(raw,http.Header{"Content-Type":{"text/html; charset=windows-1251"}},"https://example.org/")
 if e!=nil||r.Input.Body!="Привет"{t.Fatal(r,e)}
}
