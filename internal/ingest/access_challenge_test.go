package ingest
import("context";"net/http";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/crawlrun";"github.com/venomimonstro/Olya_poisk_new/internal/document")
func TestChallengeRetriedWithoutPublication(t *testing.T){
 j:=Job{ID:1,OriginID:2,Generation:3,OriginPolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/"}
 s:=&processStore{}
 p:=Processor{Store:s,Policy:eligibilityFunc(func(context.Context,Job,document.Input)error{return nil})}
 o:=crawlrun.Observation{Outcome:crawlrun.Candidate,URL:j.URL,Status:200,Header:http.Header{"Content-Type":{"text/html"}},Body:[]byte("<html><head><title>Just a moment...</title></head><body>Verify you are human. Enable JavaScript and cookies to continue.</body></html>")}
 got,e:=p.ProcessTrusted(context.Background(),j,o)
 if e!=nil||got.Outcome!=crawlrun.Retry||s.outcome!="retry"||s.committed!=0||got.Receipt!=nil{t.Fatal(got,s,e)}
}
