package ingest
import(
 "context"
 "errors"
 "net/http"
 "testing"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)
type processStore struct{ committed int; outcome string }
func(s *processStore)CommitApproved(_ context.Context,_ Job,in document.Input)(Receipt,error){s.committed++;if in.Body==""{return Receipt{},errors.New("empty body")};return Receipt{DocumentID:1,RevisionID:2},nil}
func(s *processStore)CompleteObservation(_ context.Context,_ Job,o string)error{s.outcome=o;return nil}
type eligibilityFunc func(context.Context,Job,document.Input)error
func(f eligibilityFunc)Approve(c context.Context,j Job,d document.Input)error{return f(c,j,d)}
func TestProcessCandidate(t *testing.T){
 j:=Job{ID:1,OriginID:2,Generation:3,OriginPolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/"}
 for _,tc:=range []struct{name,body string;deny bool;want crawlrun.Outcome;commits int;failed bool}{
  {"approved","<html><body>Useful page<a href='/other'>Other</a></body></html>",false,crawlrun.Candidate,1,false},
  {"restricted","<html><head><meta name='robots' content='noindex'></head><body>Page</body></html>",false,crawlrun.Restricted,0,false},
  {"policy failure","<body>Page</body>",true,"",0,true},
  {"malformed","<body><script>unclosed",false,crawlrun.Retry,0,true},
 }{
  t.Run(tc.name,func(t *testing.T){
   s:=&processStore{}
   p:=Processor{Store:s,Policy:eligibilityFunc(func(context.Context,Job,document.Input)error{if tc.deny{return errors.New("policy denied")};return nil})}
   o:=crawlrun.Observation{Outcome:crawlrun.Candidate,URL:j.URL,Status:200,Header:http.Header{"Content-Type":{"text/html"}},Body:[]byte(tc.body)}
   got,e:=p.ProcessTrusted(context.Background(),j,o)
   if (e!=nil)!=tc.failed||got.Outcome!=tc.want||s.committed!=tc.commits{t.Fatal(got,s,e)}
   if tc.want==crawlrun.Restricted&&s.outcome!="restricted"||tc.want==crawlrun.Retry&&s.outcome!="retry"{t.Fatal(s)}
  })
 }
}
func TestObservationMismatch(t *testing.T){
 if validObservation(crawlrun.Observation{Outcome:crawlrun.Gone,Status:200})||validObservation(crawlrun.Observation{Outcome:crawlrun.Missing,Status:404,Body:[]byte("body")}){t.Fatal("invalid observation accepted")}
}
