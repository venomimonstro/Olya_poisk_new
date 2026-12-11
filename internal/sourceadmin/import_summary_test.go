package sourceadmin

import("context";"encoding/json";"net/http/httptest";"net/url";"strings";"testing")

type summaryImportStub struct{bulkStub}
func(s *summaryImportStub) ImportReviewed(_ context.Context,raw,reason string,limit int)([]Imported,[]BulkResult,error){
 return []Imported{{Origin:"https://one.example.org",ID:1,Created:true},{Origin:"https://two.example.org",ID:2,Created:true},{Origin:"https://old.example.org",ID:3}},[]BulkResult{{ID:1,Status:"Добавлен, главная страница в очереди"},{ID:2,Status:"Добавлен без допуска: локальный стоп-лист"}},nil
}
func TestCompactImportResponse(t *testing.T){
 secret:=strings.Repeat("x",64);h,e:=NewAdmin(&summaryImportStub{},"127.0.0.1:8090",secret);if e!=nil{t.Fatal(e)}
 v:=url.Values{"csrf":{h.csrf},"origins":{"one.example.org\ntwo.example.org\nold.example.org"},"reason":{"reviewed"},"limit":{"500"},"reviewed":{"yes"}}
 for _,accept:=range []string{"application/json","text/html"}{
 r:=httptest.NewRequest("POST","/import",strings.NewReader(v.Encode()));r.Host=h.host;r.RemoteAddr="127.0.0.1:12345";r.SetBasicAuth("operator",secret);r.Header.Set("Origin",h.origin);r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("Accept",accept)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal(w.Code,w.Body.String())}
 if strings.Contains(w.Body.String(),"one.example.org"){t.Fatal("per-domain import output")}
 if accept=="application/json"{var got ImportSummary;if e=json.Unmarshal(w.Body.Bytes(),&got);e!=nil||got.Processed!=3||got.Created!=2||got.Existing!=1||got.Queued!=1||got.Blocked!=1{t.Fatal(got,e)}}
 }
}
