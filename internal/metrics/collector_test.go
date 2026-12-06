package metrics
import("context";"net/http/httptest";"strings";"testing")
type testStore func(context.Context,string,Event)error
func(f testStore)Collect(c context.Context,o string,e Event)error{return f(c,o,e)}
func TestCollector(t *testing.T){
 validBody:=`{"counter":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","kind":"pageview","key":"home"}`
 for _,tc:=range []struct{origin,body string;err error;status,calls int}{
 {"https://example.org",validBody,nil,204,1},
 {"https://example.org",validBody,ErrQuota,429,1},
 {"https://example.org",validBody,ErrRejected,403,1},
 {"https://example.org/path",validBody,nil,403,0},
 {"null",validBody,nil,403,0},
 {"https://example.org",strings.Replace(validBody,`"home"`,`"user@example.org"`,1),nil,400,0},
 {"https://example.org",strings.Replace(validBody,`"home"`,`"home","url":"https://example.org/?secret=x"`,1),nil,400,0},
 {"https://example.org",validBody+strings.Repeat(" ",1024),nil,400,0},
 }{
 calls:=0;h,_:=NewHandler(testStore(func(_ context.Context,o string,e Event)error{calls++;if o!=tc.origin||e.Key!="home"{t.Fatal(o,e)};return tc.err}),1)
 r:=httptest.NewRequest("POST","/v1/events",strings.NewReader(tc.body));r.Header.Set("Origin",tc.origin);r.Header.Set("Content-Type","text/plain")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=tc.status||calls!=tc.calls{t.Fatal(tc,w.Code,calls)}
 }
}
