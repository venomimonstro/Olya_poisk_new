package sitemap
import("testing";"strings")
func TestParse(t *testing.T){
 var got []Entry
 r,e:=Parse(strings.NewReader("<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\"><url><loc>https://example.com/?a=1&amp;b=2</loc><lastmod>2026-01-01</lastmod></url></urlset>"),func(x Entry)error{got=append(got,x);return nil})
 if e!=nil||r.Entries!=1||got[0].Location!="https://example.com/?a=1&b=2"{t.Fatal(r,got,e)}
}
func TestRejectXML(t *testing.T){
 for _,s:=range []string{"<!DOCTYPE x><urlset/>","<urlset><url><loc>x</loc><loc>y</loc></url></urlset>","<urlset><url><loc><x/></loc></url></urlset>","<urlset>","<urlset/><urlset/>"}{
 if _,e:=Parse(strings.NewReader(s),func(Entry)error{return nil});e==nil{t.Fatal(s)}
 }
}
