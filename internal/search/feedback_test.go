package search
import("testing";"time")
func TestFeedbackBoundedAndSingleUse(t *testing.T){
 now:=time.Now();f:=NewFeedback(false)
 token:=f.Issue("example.org",1,now)
 if token==""||!f.Click(token,now)||f.Click(token,now){t.Fatal("single use")}
 token=f.Issue("example.org",2,now)
 if f.Click(token,now.Add(feedbackTTL)){t.Fatal("expired")}
 if f.Multiplier("example.org",now)!=1{t.Fatal("observation only")}
 snap:=f.Snapshot(now);if snap["rendered_links"]!=uint64(2)||snap["observed_clicks"]!=uint64(1){t.Fatal(snap)}
}
func TestFeedbackPositionAdjustedCap(t *testing.T){
 now:=time.Now();f:=NewFeedback(true)
 for i:=0;i<1000;i++{k:=f.Issue("other.example",1,now);if i<100{f.Click(k,now)}}
 for i:=0;i<300;i++{k:=f.Issue("good.example",1,now);if i<150{f.Click(k,now)}}
 v:=f.Multiplier("good.example",now);if v<=1||v>1.02{t.Fatal(v)}
 if f.Multiplier("unknown.example",now)!=1||f.Multiplier("good.example",now.Add(25*time.Hour))!=1{t.Fatal("neutral missing or expired")}
}
