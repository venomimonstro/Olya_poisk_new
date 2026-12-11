package sitemap

import (
 "context"
 "fmt"
 "strings"
 "testing"
 "time"
)

func TestProgressiveSitemapCoverage(t *testing.T){
 var b strings.Builder;b.WriteString("<urlset>")
 for i:=0;i<500;i++{fmt.Fprintf(&b,"<url><loc>https://example.org/catalog/%d</loc></url>",i)}
 b.WriteString("<url><loc>https://example.org/admin/x</loc></url><url><loc>https://other.org/a</loc></url></urlset>")
 known:=map[string]bool{"https://example.org/catalog/0":true}
 now:=time.Date(2026,12,11,0,0,0,0,time.UTC)
 var rounds int
 for ;rounds<30;rounds++{
  out,e:=PlanProgressive(context.Background(),"https://example.org/sitemap.xml",1,[]byte(b.String()),now,func(u string)bool{return known[u]})
  if e!=nil||len(out.Pages)>MaxPages||out.Entries!=502{t.Fatal(out,e)}
  for _,u:=range out.Pages{if known[u]||!strings.HasPrefix(u,"https://example.org/catalog/"){t.Fatal(u)};known[u]=true}
  if !out.More{break}
  if len(out.Pages)==0{t.Fatal("no progress")}
 }
 if len(known)!=500||rounds>=30{t.Fatal(len(known),rounds)}
 out,e:=PlanProgressive(context.Background(),"https://example.org/sitemap.xml",1,[]byte(b.String()),now,func(u string)bool{return known[u]})
 if e!=nil||out.More||len(out.Pages)!=0{t.Fatal(out,e)}
}
func TestProgressiveChildMaps(t *testing.T){
 var b strings.Builder;b.WriteString("<sitemapindex>")
 for i:=0;i<20;i++{fmt.Fprintf(&b,"<sitemap><loc>https://example.org/map%d.xml</loc></sitemap>",i)}
 b.WriteString("</sitemapindex>")
 known:=map[string]bool{}
 for i:=0;i<5;i++{
  out,e:=PlanProgressive(context.Background(),"https://example.org/sitemap.xml",1,[]byte(b.String()),time.Now(),func(u string)bool{return known[u]})
  if e!=nil||len(out.Maps)!=4||out.More!=(i<4){t.Fatal(out,e)}
  for _,u:=range out.Maps{if known[u]{t.Fatal(u)};known[u]=true}
 }
 if len(known)!=20{t.Fatal(known)}
}
func TestProgressiveMalformedDiscard(t *testing.T){
 out,e:=PlanProgressive(context.Background(),"https://example.org/sitemap.xml",1,[]byte("<urlset><url><loc>https://example.org/item</loc></url>"),time.Now(),func(string)bool{return false})
 if e==nil||len(out.Pages)+len(out.Maps)!=0{t.Fatal(out,e)}
}

func TestProgressiveRoots(t *testing.T){
 source:="https://example.org/"
 var raw []string
 for i:=0;i<20;i++{raw=append(raw,fmt.Sprintf("%smap%d.xml",source,i))}
 raw=append(raw,"https://other.org/map.xml",raw[0],source+"map.xml?q=1")
 candidates:=RootCandidates(source,raw);if len(candidates)!=20{t.Fatal(candidates)}
 known:=map[string]bool{}
 for round:=0;round<5;round++{
  var fresh []string;for _,u:=range candidates{if !known[u]{fresh=append(fresh,u)}}
  selected:=Roots(source,fresh);if len(selected)!=4{t.Fatal(selected)}
  for _,u:=range selected{if known[u]{t.Fatal(u)};known[u]=true}
 }
 if len(known)!=20{t.Fatal(known)}
}
