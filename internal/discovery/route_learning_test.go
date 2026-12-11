package discovery

import("fmt";"testing")
func TestAdaptiveRouteEvidence(t *testing.T){
 base:="https://example.org/"
 var obs []RouteObservation
 for i:=0;i<8;i++{
  obs=append(obs,RouteObservation{URL:fmt.Sprintf("%sarchive/item-%d",base,i),Hash:fmt.Sprintf("%064x",1),Profiled:true})
  obs=append(obs,RouteObservation{URL:fmt.Sprintf("%scatalog/item-%d",base,i),Hash:fmt.Sprintf("%064x",i+100),Profiled:true,Flags:1})
 }
 h:=LearnRoutes(obs)
 if h["archive"]!=-8||h["catalog"]!=3||h.Adjustment(base+"contacts/address")!=0||h.Adjustment(base+"unknown/a")!=0{t.Fatal(h)}
 if h.Priority(base+"catalog/new")<=QueuePriority(base+"catalog/new")||h.Priority(base+"archive/new")>=QueuePriority(base+"archive/new")&&QueuePriority(base+"archive/new")>20{t.Fatal("priority")}
 if len(LearnRoutes(obs[:4]))!=0{t.Fatal("insufficient evidence")}
}
func TestKnownLinksDoNotConsumeSlots(t *testing.T){
 base:="https://example.org/";var links []string;known:=map[string]bool{}
 for i:=0;i<8;i++{u:=fmt.Sprintf("%scatalog/item-%d",base,i);links=append(links,u);if i<4{known[u]=true}}
 out:=SelectAdaptive(base,links,known,nil)
 if len(out)!=4{t.Fatal(out)}
 for _,u:=range out{if known[u]{t.Fatal(u)}}
}
func TestAdaptivePreservesExplorationAndLimits(t *testing.T){
 base:="https://example.org/";links:=[]string{base+"catalog/a",base+"catalog/b",base+"catalog/c",base+"catalog/d",base+"other/a",base+"contacts",base+"admin/x",base+"a.pdf"}
 h:=RouteHints{"catalog":-8}
 out:=SelectAdaptive(base,links,nil,h)
 if len(out)!=4{t.Fatal(out)}
 contact:=false
 for _,u:=range out{if u==base+"contacts"{contact=true};if u==base+"admin/x"||u==base+"a.pdf"{t.Fatal(u)}}
 if !contact{t.Fatal("contact not preserved",out)}
}

func TestRejectedRouteEvidence(t *testing.T){
 base:="https://example.org/"
 var obs []RouteObservation
 for i:=0;i<6;i++{obs=append(obs,RouteObservation{URL:fmt.Sprintf("%sbroken/item-%d",base,i),Rejected:true})}
 for i:=0;i<8;i++{obs=append(obs,RouteObservation{URL:fmt.Sprintf("%scatalog/item-%d",base,i),Hash:fmt.Sprintf("%064x",i+1),Profiled:true,Flags:1})}
 h:=LearnRoutes(obs)
 if h["broken"]!=-8||h["catalog"]!=3{t.Fatal(h)}
 if len(LearnRoutes(obs[:5]))!=0{t.Fatal("insufficient rejected evidence")}
 if h.Priority(base+"broken/new")>=QueuePriority(base+"broken/new"){t.Fatal("rejected route was not deprioritized")}
}
