package search
import("context";"testing")
func TestEquivalentBrandPlan(t *testing.T){
 for _,v:=range []struct{raw,want string}{
 {"купить бмв х5 Москва","купить bmw x5 москва OR купить бмв x5 москва"},
 {"тойота камри","toyota камри OR тойота камри"},
 {"айфон 15 pro","iphone 15 pro OR айфон 15 pro"},
 {"bmw ремонт","bmw ремонт OR бмв ремонт"},
 {"bmw toyota",""},{"bmw без кредита",""},{"site:example.org bmw",""},{"\"бмв\"",""},
 }{if got:=equivalentBrandPlan(v.raw,nil);got!=v.want{t.Fatal(v,got)}}
}
func TestMorphologicalPresentationEvidence(t *testing.T){
 for _,v:=range []struct{q,title string}{{"ремонт квартиры","Ремонт квартир"},{"стоматолог","Услуги стоматолога"},{"bmw","БМВ"},{"ноутбук","Ноутбуки"}}{
  p,_:=Parse(v.q);if presentationScore(v.title,p)<=0{t.Fatal(v)}
 }
 p,_:=Parse("bmw x5");if presentationScore("BMW X5",p)<=presentationScore("BMW X6",p){t.Fatal("model score")}
}
func TestCityAloneCannotRescueUnrelatedTitle(t *testing.T){
 p,_:=Parse("стоматология Москва")
 if topicalEvidence(p,Hit{Title:"Москва — новости города"},Presentation{Description:"Стоматология и услуги врачей"}){t.Fatal("city-only primary match")}
 if !topicalEvidence(p,Hit{Title:"Стоматология в Москве"},Presentation{}){t.Fatal("valid local result")}
}
func TestCuratedSynonymReachable(t *testing.T){
 q:="какой ноутбук лучше"
 got,e:=searchWebQuery(context.Background(),q,func(_ context.Context,v string)([]Hit,error){
  if v=="лэптоп"{return []Hit{{Title:"Лэптоп — обзор"}},nil};return nil,nil
 },nil)
 if e!=nil||len(got.Hits)!=1{t.Fatal(got,e)}
}
