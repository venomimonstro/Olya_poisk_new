package sourceadmin
import("context";"net/url";"net/http/httptest";"strings";"testing")
type bulkStub struct{AdminBackend; sources []Source; calls int}
func(s *bulkStub)List(_ context.Context,after int64,limit int)([]Source,error){var out []Source;for _,x:=range s.sources{if x.ID>after&&len(out)<limit{out=append(out,x)}};return out,nil}
func(s *bulkStub)Policy(_ context.Context,id,version int64,approve bool,limit int,reason string)(int64,error){s.calls++;return version+1,nil}
func(s *bulkStub)Seed(_ context.Context,id,version int64,raw,kind,reason string)(string,error){s.calls++;return "queued",nil}
func(s *bulkStub)Queue(context.Context,int64)([]QueueItem,error){return nil,nil}
func(s *bulkStub)Audit(context.Context,int64)([]AuditItem,error){return nil,nil}
func(s *bulkStub)Seeds(context.Context,int64)([]SeedAudit,error){return nil,nil}
func TestBulkValidation(t *testing.T){
 v:=url.Values{"csrf":{"token"},"action":{"start_all"},"limit":{"100"},"reason":{"reviewed"},"reviewed":{"yes"},"visible":{"1:1","2:1"}}
 items,action,limit,reason,e:=parseBulk(v);if e!=nil||len(items)!=2||action!="start_all"||limit!=100{t.Fatal(items,e)}
 s:=&bulkStub{sources:[]Source{{ID:1,Origin:"https://zr.ru",PolicyVersion:1},{ID:2,Origin:"https://www.autonews.ru",PolicyVersion:1}}}
 got:=runBulk(context.Background(),s,items,action,limit,reason);if s.calls!=4||len(got)!=2||!strings.Contains(got[0].Status,"в очереди"){t.Fatal(got,s.calls)}
 v.Del("reviewed");if _,_,_,_,e=parseBulk(v);e==nil{t.Fatal("unreviewed")}
 v.Set("reviewed","yes");v.Set("action","start_selected");v.Set("selected","3:1");if _,_,_,_,e=parseBulk(v);e==nil{t.Fatal("not shown")}
}
func TestAdminBrowserCardAndBulk(t *testing.T){
 s:=&bulkStub{sources:[]Source{{ID:1,Origin:"https://zr.ru",PolicyVersion:1,DiscoveryLimit:50}}}
 secret:=strings.Repeat("x",64);h,e:=NewAdmin(s,"127.0.0.1:8090",secret);if e!=nil{t.Fatal(e)}
 if e=h.SetProxyOrigin("https://192.0.2.1:8443");e!=nil{t.Fatal(e)}
 for _,path:=range []string{"/","/source?id=1"}{
 r:=httptest.NewRequest("GET",path,nil);r.Host=h.proxyHost;r.RemoteAddr="127.0.0.1:12345";r.SetBasicAuth("operator",secret);r.Header.Set("Sec-Fetch-Site","cross-site")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200||!strings.Contains(w.Body.String(),"zr.ru"){t.Fatal(path,w.Code,w.Body.String())}
 }
 v:=url.Values{"csrf":{h.csrf},"action":{"start_all"},"limit":{"100"},"reason":{"reviewed"},"reviewed":{"yes"},"visible":{"1:1"}}
 r:=httptest.NewRequest("POST","/bulk",strings.NewReader(v.Encode()));r.Host=h.proxyHost;r.RemoteAddr="127.0.0.1:12345";r.SetBasicAuth("operator",secret);r.Header.Set("Origin",h.proxyOrigin);r.Header.Set("Sec-Fetch-Site","cross-site");r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200||s.calls!=2||!strings.Contains(w.Body.String(),"в очереди"){t.Fatal(w.Code,s.calls,w.Body.String())}
}
