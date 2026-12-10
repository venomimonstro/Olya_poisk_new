package document
import("testing";"strings")
func TestCanonicalRevisionIdentity(t *testing.T){
 a,e:=Prepare(Input{Body:"Some useful content"});if e!=nil{t.Fatal(e)}
 b,e:=Prepare(Input{Body:a.Body,CanonicalHash:strings.Repeat("a",64)})
 if e!=nil||a.RevisionHash==b.RevisionHash||a.ContentHash!=b.ContentHash{t.Fatal(b,e)}
 if _,e=Prepare(Input{Body:a.Body,CanonicalHash:"invalid"});e==nil{t.Fatal("invalid digest")}
}
