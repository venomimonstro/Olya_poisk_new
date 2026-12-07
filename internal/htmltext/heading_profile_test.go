package htmltext

import "testing"

func TestHeadingStructure(t *testing.T){
 raw:=[]byte("<html><body><h1>Title</h1><h3>Skipped</h3><template><h2>Hidden</h2></template><h2>Section</h2><h6>Deep</h6></body></html>")
 r,e:=Extract(raw,headers(),"https://example.org/")
 if e!=nil{t.Fatal(e)}
 p:=r.Input.HeadingStructure
 if !p.Observed||p.Counts!=[6]int{1,1,1,0,0,1}||p.Skips!=2{t.Fatal(p)}
 r,e=Extract([]byte("<html><body><p>Body without headings</p></body></html>"),headers(),"https://example.org/")
 if e!=nil||!r.Input.HeadingStructure.Observed||r.Input.HeadingStructure.Counts!=[6]int{}{t.Fatal(r,e)}
}
