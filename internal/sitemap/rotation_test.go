package sitemap

import (
 "context"
 "fmt"
 "reflect"
 "strings"
 "testing"
 "time"
)

func TestRotatingStrata(t *testing.T){
 build:=func(reverse bool)[]byte{
  var b strings.Builder;b.WriteString("<urlset>")
  for n:=0;n<600;n++{i:=n;if reverse{i=599-n};fmt.Fprintf(&b,"<url><loc>https://example.org/g%d/%d</loc></url>",i%60,i)}
  b.WriteString("</urlset>");return []byte(b.String())
 }
 now:=time.Date(2026,12,6,12,0,0,0,time.UTC);source:="https://example.org/sitemap.xml"
 plan:=func(body []byte,at time.Time)Traversal{p,e:=PlanAt(context.Background(),source,1,body,at);if e!=nil||len(p.Pages)!=MaxPages||!p.Partial{t.Fatal(p,e)};return p}
 a:=plan(build(false),now);b:=plan(build(true),now);if !reflect.DeepEqual(a,b){t.Fatal("order-dependent selection",a,b)}
 if !reflect.DeepEqual(a,plan(build(false),now.Add(time.Hour))){t.Fatal("unstable same epoch")}
 c:=plan(build(false),now.Add(7*24*time.Hour));if reflect.DeepEqual(a.Pages,c.Pages){t.Fatal("no rotation")}
 seen:=map[string]bool{};for _,v:=range c.Pages{if seen[v]{t.Fatal("duplicate",v)};seen[v]=true}
}
func TestLastmodHint(t *testing.T){
 now:=time.Date(2026,12,6,12,0,0,0,time.UTC)
 for _,v:=range []string{"", "tomorrow", "2026-12-07", "2026-11-01", "2026-12-06T13:00:00Z"}{if _,ok:=recentLastmod(v,now);ok{t.Fatal(v)}}
 for _,v:=range []string{"2026-12-06","2026-12-06T11:00:00Z"}{if _,ok:=recentLastmod(v,now);!ok{t.Fatal(v)}}
 var b strings.Builder;b.WriteString("<urlset>")
 for i:=0;i<400;i++{fmt.Fprintf(&b,"<url><loc>https://example.org/g%d/%d</loc></url>",i%40,i)}
 b.WriteString("<url><loc>https://example.org/fresh</loc><lastmod>2026-12-06T11:00:00Z</lastmod></url></urlset>")
 p,e:=PlanAt(context.Background(),"https://example.org/sitemap.xml",1,[]byte(b.String()),now);if e!=nil||len(p.Pages)!=MaxPages{t.Fatal(p,e)}
 found:=false;for _,v:=range p.Pages{if v=="https://example.org/fresh"{found=true}};if !found{t.Fatal("hint lost")}
}
