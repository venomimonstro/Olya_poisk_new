package ingest

import("context";"net/http";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/crawlrun";"github.com/venomimonstro/Olya_poisk_new/internal/document")
type qualityStore struct{processStore;reason document.QualityReason}
func(s *qualityStore)CompleteQuality(_ context.Context,_ Job,r document.QualityReason)error{s.reason=r;return nil}
func TestQualityRejectsBeforeCommit(t *testing.T){
 j:=Job{ID:1,OriginID:2,Generation:3,OriginPolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/"}
 s:=&qualityStore{}
 p:=Processor{Store:s,Policy:eligibilityFunc(func(context.Context,Job,document.Input)error{return nil})}
 o:=crawlrun.Observation{Outcome:crawlrun.Candidate,URL:j.URL,Status:200,Header:http.Header{"Content-Type":{"text/html"}},Body:[]byte("<html><head><title>Домен продаётся</title></head><body><h1>Домен продаётся</h1><p>Домен выставлен на продажу.</p><a href='/other'>Купить этот домен</a></body></html>")}
 got,e:=p.ProcessTrusted(context.Background(),j,o)
 if e!=nil||got.Outcome!=crawlrun.QualityRejected||got.QualityReason!=document.QualityParked||s.reason!=document.QualityParked||s.committed!=0||got.Receipt!=nil||len(got.Links)!=0{t.Fatal(got,s,e)}
 if validObservation(crawlrun.Observation{Outcome:crawlrun.QualityRejected,URL:j.URL,Status:200}){t.Fatal("worker supplied quality decision accepted")}
 if e=(Store{}).CompleteQuality(context.Background(),j,document.QualityOK);e!=ErrRejected{t.Fatal(e)}
 if e=(Store{}).CompleteObservation(context.Background(),j,"quality_rejected");e!=ErrRejected{t.Fatal(e)}
}
