package document
import("testing";"strings";"unicode/utf8")
func TestPrepare(t *testing.T){
 a,e:=Prepare(Input{Title:"Первый",Body:"текст\n   документа"});if e!=nil{t.Fatal(e)}
 b,e:=Prepare(Input{Title:"Второй",Body:"текст документа"});if e!=nil{t.Fatal(e)}
 if a.ContentHash!=b.ContentHash||a.RevisionHash==b.RevisionHash{t.Fatal("hash separation")}
 c,e:=Prepare(Input{Body:strings.Repeat("ё",2000)});if e!=nil||!utf8.ValidString(c.Snippet)||len(c.Snippet)>2048{t.Fatal(e)}
 if _,e:=Prepare(Input{Body:" "});e==nil{t.Fatal("empty accepted")}
}
func TestEntityGuard(t *testing.T){
 body:=strings.Repeat("описание товара модель комплектация характеристики ",20)
 a,_:=Prepare(Input{Body:body,EntityKey:"sku-1"})
 b,_:=Prepare(Input{Body:body,EntityKey:"sku-2"})
 if NearCandidate(a,b)||!NearCandidate(a,a){t.Fatal("entity separation")}
}
