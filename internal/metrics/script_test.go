package metrics
import("context";"net/http/httptest";"strings";"testing")
func TestCounterAndCORS(t *testing.T){
 h,_:=NewHandler(testStore(func(context.Context,string,Event)error{return nil}),1)
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/counter.js",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),"OLYMetrics")||!strings.Contains(w.Header().Get("Content-Type"),"javascript"){t.Fatal(w.Code)}
 r:=httptest.NewRequest("POST","/v1/events",strings.NewReader(`{"counter":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","kind":"goal","key":"lead"}`));r.Header.Set("Origin","https://example.org");r.Header.Set("Content-Type","text/plain;charset=UTF-8")
 w=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=204||w.Header().Get("Access-Control-Allow-Origin")!="https://example.org"||w.Header().Get("Access-Control-Allow-Credentials")!=""{t.Fatal(w.Code,w.Header())}
}
