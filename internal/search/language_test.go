package search
import("context";"reflect";"testing")
func TestExactForms(t *testing.T){
 p,e:=Parse(`=квартиры ="ремонт квартир" 1C-Bitrix -="BMW X5" site:example.org`)
 if e!=nil||len(p.Branches[0])!=3||len(p.Excluded)!=1||!p.Excluded[0].Exact||p.Site!="example.org"{t.Fatal(p,e)}
 for _,term:=range append(p.Branches[0],p.Excluded...){
  if !term.Exact{t.Fatal(term)}
  c,e:=clause(term);if e!=nil||c["query_string"]==nil{t.Fatal(c,e)}
 }
 c,e:=clause(p.Branches[0][1]);if e!=nil||c["query_string"]!=`@(title,headings,body) ="ремонт квартир"`{t.Fatal(c,e)}
 for _,q:=range []string{"=","= @title","=a|b","=a*","=a:b",`="a|b"`}{if _,e:=Parse(q);e==nil{t.Fatal(q)}}
 ordinary,_:=Parse("квартиры");if ordinary.Branches[0][0].Exact||candidateKey(ordinary)==candidateKey(Plan{Branches:[][]Term{{p.Branches[0][0]}}}){t.Fatal("exact cache collision")}
 mixed,_:=Parse("ремонт OR =ремонт");if len(distinctBranches(mixed.Branches))!=2{t.Fatal("dedup lost exact mode")}
}
func TestReviewedLexicon(t *testing.T){
 lex,e:=ParseLexicon("термостат\nсиноним:тепловой насос\tтеплонасос\n")
 if e!=nil{t.Fatal(e)}
 if a:=lex.corrections("термостта");len(a)==0||a[0]!="термостат"{t.Fatal(a)}
 if a:=lex.corrections("тепловой насос");len(a)==0||a[0]!="теплонасос"{t.Fatal(a)}
 if a:=lex.corrections("ноутбук x5");len(a)!=0{t.Fatal(a)}
 if _,e=ParseLexicon("синоним:ноутбук\tтелефон");e==nil{t.Fatal("conflicting alias")}
 if _,e=ParseLexicon("bad|term");e==nil{t.Fatal("bad dictionary")}
 var calls []string
 got,e:=searchWithLexicon(context.Background(),"тепловой насос",func(_ context.Context,q string)([]Hit,error){calls=append(calls,q);if q=="теплонасос"{return []Hit{{DocumentID:1}},nil};return nil,nil},lex)
 if e!=nil||got.Suggestion!="теплонасос"||len(got.Hits)!=0||!reflect.DeepEqual(calls,[]string{"тепловой насос","теплонасос"}){t.Fatal(got,e,calls)}
}
