package sitemap

import (
 "context"
 "fmt"
 "strings"
 "testing"
)
func TestTraversal(t *testing.T){
 ctx:=context.Background();source:="https://example.org/sitemap.xml"
 raw:=[]string{"https://example.org/other.xml","https://other.org/sitemap.xml","https://example.org/sitemap.xml","https://example.org/x.xml?q=1","https://example.org/other.xml"}
 roots:=Roots(source,raw);if len(roots)!=1||roots[0]!=raw[0]{t.Fatal(roots)}
 var b strings.Builder;b.WriteString("<sitemapindex>")
 for i:=0;i<20;i++{fmt.Fprintf(&b,"<sitemap><loc>https://example.org/map%d.xml</loc></sitemap>",i)}
 b.WriteString("</sitemapindex>")
 out,e:=Plan(ctx,source,1,[]byte(b.String()));if e!=nil||len(out.Maps)!=4||!out.Partial||len(out.Pages)!=0{t.Fatal(out,e)}
 out,e=Plan(ctx,source,3,[]byte(b.String()));if e!=nil||len(out.Maps)!=0||!out.Partial{t.Fatal(out,e)}
 b.Reset();b.WriteString("<urlset>")
 for i:=0;i<40;i++{fmt.Fprintf(&b,"<url><loc>https://example.org/g%d/%d</loc></url>",i%8,i)}
 b.WriteString("<url><loc>https://example.org/admin/x</loc></url><url><loc>https://other.org/a</loc></url></urlset>")
 out,e=Plan(ctx,source,1,[]byte(b.String()));if e!=nil||len(out.Pages)!=40||!out.Partial||len(out.Maps)!=0{t.Fatal(out,e)}
 for _,v:=range out.Pages{if !strings.HasPrefix(v,"https://example.org/g"){t.Fatal(v)}}
}
func TestTraversalRejectPartialXML(t *testing.T){
 source:="https://example.org/sitemap.xml"
 for _,body:=range []string{"<urlset><url><loc>https://example.org/a</loc></url>","<!DOCTYPE urlset><urlset/>","<urlset><url><loc>https://example.org/a</loc><loc>https://example.org/b</loc></url></urlset>"}{
  got,e:=Plan(context.Background(),source,1,[]byte(body));if e==nil||len(got.Pages)+len(got.Maps)!=0{t.Fatal(got,e)}
 }
}

func TestBroadSitemapSingleProductRoute(t *testing.T){
 var b strings.Builder
 b.WriteString("<urlset>")
 for i:=0;i<500;i++{fmt.Fprintf(&b,"<url><loc>https://example.org/catalog/%d</loc></url>",i)}
 for i:=0;i<50;i++{fmt.Fprintf(&b,"<url><loc>https://example.org/password-reset/%d</loc></url>",i)}
 b.WriteString("</urlset>")
 out,e:=Plan(context.Background(),"https://example.org/sitemap.xml",1,[]byte(b.String()))
 if e!=nil||len(out.Pages)!=sitemapSamplePerGroup||!out.Partial{t.Fatal(out,e)}
 for _,v:=range out.Pages{if !strings.HasPrefix(v,"https://example.org/catalog/"){t.Fatal(v)}}
}
