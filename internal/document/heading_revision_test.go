package document

import "testing"

func TestHeadingRevision(t *testing.T){
 in:=Input{Title:"Page",Body:"Body",Headings:"Heading"}
 old,e:=Prepare(in);if e!=nil{t.Fatal(e)}
 in.HeadingStructure.Observed=true
 in.HeadingStructure.Add(1)
 a,e:=Prepare(in);if e!=nil{t.Fatal(e)}
 if a.HeadingProfile!="v1:1:0:0:0:0:0:0"||a.RevisionHash==old.RevisionHash||a.ContentHash!=old.ContentHash{t.Fatal(a)}
 in.HeadingStructure.Add(3)
 b,e:=Prepare(in);if e!=nil||b.RevisionHash==a.RevisionHash||b.ContentHash!=a.ContentHash{t.Fatal(b,e)}
}
