package discovery
import("fmt";"testing")
func TestStrongNoiseLimit(t *testing.T){
 var obs []RouteObservation
 for i:=0;i<10;i++{obs=append(obs,RouteObservation{URL:fmt.Sprintf("https://example.org/spam/%d",i),Rejected:true})}
 h:=LearnRoutes(obs)
 if h["spam"]!=-12{t.Fatal(h)}
 got:=h.LimitNoise([]string{"https://example.org/spam/1","https://example.org/spam/2","https://example.org/news/1","https://example.org/news/2"})
 if len(got)!=3||got[1]!="https://example.org/news/1"{t.Fatal(got)}
 if len((RouteHints{"spam":-8}).LimitNoise([]string{"https://example.org/spam/1","https://example.org/spam/2"}))!=2{t.Fatal("weak signal suppressed")}
}
