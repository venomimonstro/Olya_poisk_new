package sitemap
import("fmt";"testing")
func TestBoundedSample(t *testing.T){
 s,e:=NewSampler("https://example.com/",4,3);if e!=nil{t.Fatal(e)}
 for i:=0;i<10000;i++{if e=s.Add(Entry{Location:fmt.Sprintf("https://example.com/product/%d",i)});e!=nil{t.Fatal(e)}}
 for i:=0;i<100;i++{s.Add(Entry{Location:fmt.Sprintf("https://example.com/section%d/a",i)})}
 s.Add(Entry{Location:"https://other.example/a"})
 gs,rejected:=s.Groups();if len(gs)>4||rejected!=1{t.Fatal(len(gs),rejected)}
 for _,g:=range gs{if len(g.Entries)>3{t.Fatal(g)};if g.Pattern=="/product/{id}"&&g.Observations!=10000{t.Fatal(g)}}
}
