package crawlrun
import "testing"
func TestRootSitemapEligible(t *testing.T){
 for _,v:=range []struct{path string;observed,result Outcome;status int;want bool}{
 {"/",Denied,Denied,0,true},{"/",Missing,Missing,404,true},{"/",Gone,Gone,410,true},
 {"/",Candidate,Restricted,200,true},{"/",Restricted,Restricted,403,false},
 {"/",NotModified,NotModified,304,true},{"/",Candidate,QualityRejected,200,false},
 {"/",Retry,Retry,503,false},{"/article",Denied,Denied,0,false},{"/?q=x",Denied,Denied,0,false},
 }{
  l:=Lease{URL:"https://example.org"+v.path};o:=Observation{URL:l.URL,Outcome:v.observed,Status:v.status,Sitemaps:[]string{"https://example.org/sitemap.xml"}}
  if RootSitemapEligible(l,o,v.result)!=v.want{t.Fatal(v)}
  l.SitemapDepth=1;if RootSitemapEligible(l,o,v.result){t.Fatal("nested map treated as root")}
 }
}
