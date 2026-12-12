package sourceadmin
import("bytes";"strings";"testing";"time")
func TestIndexFunnelR35(t *testing.T){
 var b bytes.Buffer
 p:=FunnelReport{Current:&FunnelSnapshot{Sample:time.Now(),IndexFunnel:IndexFunnel{Candidates:1007200,Sites:36478,Approved:36440,Pages:61667,PublishedSites:20000,PendingLimit:100,Queued:90,Leased:10}}}
 if e:=funnelLayout.Execute(&b,p);e!=nil{t.Fatal(e)}
 for _,s:=range []string{"1\u202f007\u202f200","61\u202f667","20\u202f000","Очередь заполнена","48 часов"}{if !strings.Contains(b.String(),s){t.Fatal(s)}}
 b.Reset();if e:=funnelLayout.Execute(&b,FunnelReport{});e!=nil||!strings.Contains(b.String(),"Снимок индекса ещё не получен"){t.Fatal(e)}
}
