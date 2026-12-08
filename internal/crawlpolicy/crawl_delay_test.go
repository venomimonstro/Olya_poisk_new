package crawlpolicy

import (
 "testing"
 "time"
)
func TestCrawlDelayExtension(t *testing.T){
 for _,tc:=range []struct{body string;want time.Duration;invalid bool}{
  {"User-agent: *\nCrawl-delay: 1.01\n",2*time.Second,false},
  {"User-agent: *\nCrawl-delay: 50\nUser-agent: OLYBot\nCrawl-delay: 3\nUser-agent: OLYBot\nCrawl-delay: 4.2\n",5*time.Second,false},
  {"User-agent: Other\nCrawl-delay: 99999\nUser-agent: *\nCrawl-delay: 0\n",0,false},
  {"User-agent: *\nCrawl-delay: 301\n",0,true},
  {"User-agent: *\nCrawl-delay: 1e2\n",0,true},
  {"User-agent: *\nCrawl-delay: NaN\n",0,true},
  {"User-agent: *\nCrawl-delay: -1\n",0,true},
  {"User-agent: *\nCrawl-delay: 300.000001\n",0,true},
 }{
  r,e:=ParseRobots([]byte(tc.body),"OLYBot")
  if (e!=nil)!=tc.invalid||e==nil&&r.CrawlDelay!=tc.want{t.Fatalf("%q: %v %v",tc.body,r,e)}
 }
 p,e:=PlanObservation("pacing_deferred",5);if e!=nil||p.Hide||!p.Retry||p.Delay!=time.Minute{t.Fatal(p,e)}
}
