package fetchrpc

import("context";"net";"net/http";"path/filepath";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/fetch")
func TestConditionalRPC(t *testing.T){
 token:=strings.Repeat("x",43);calls:=0
 h:=&handler{token,func(_ context.Context,q request)(fetch.Result,error){calls++;if q.Kind!=fetch.Page||q.ETag!=`"v1"`{t.Fatal(q)};headers:=make(http.Header);headers.Set("ETag",q.ETag);headers.Set("Vary","Accept-Encoding");headers.Set("Set-Cookie","secret");return fetch.Result{URL:q.URL,Status:304,Header:headers},nil},make(chan struct{},1)}
 sock:=filepath.Join(t.TempDir(),"s.sock");l,e:=net.Listen("unix",sock);if e!=nil{t.Fatal(e)}
 srv:=&http.Server{Handler:h};done:=make(chan error,1);go func(){done<-srv.Serve(l)}();defer func(){srv.Close();<-done}()
 r,e:=NewRemote(sock,token);if e!=nil{t.Fatal(e)}
 if _,e=r.FetchConditional(context.Background(),"https://example.org/","*");e==nil{t.Fatal("wildcard accepted")}
 got,e:=r.FetchConditional(context.Background(),"https://example.org/",`"v1"`);if e!=nil||got.Status!=304||fetch.ResponseETag(got.Header)!=`"v1"`||got.Header.Get("Set-Cookie")!=""||calls!=1{t.Fatal(got,e,calls)}
}
