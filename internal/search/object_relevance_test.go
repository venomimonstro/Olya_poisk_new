package search
import("context";"testing")
func TestObjectRelevance(t *testing.T){
 for _,tc:=range []struct{q,title,snippet string;want bool}{
 {"купить квартиру","Купить автомобиль в Москве","Продажа авто",false},
 {"купить квартиру","Продажа квартир в Москве","Жилой комплекс",true},
 {"купить квартиру","Купить автомобиль","Недвижимость",false},
 {"купить квартиру","Купить автомобиль","Квартиры и ипотека",false},
 {"купить квартиру","Новостройки Москвы","Квартиры от застройщика",true},
 {"купить BMW X5","BMW X3 — продажа","В наличии",false},
 {"купить BMW X5","BMW X5 — продажа","В наличии",true},
 {"купить ноутбук","Купить смартфон","",false},
 {"купить ноутбук","Продажа ноутбуков","",true},
 }{ctx:=context.WithValue(context.Background(),objectKey{},objectRequirements(tc.q,nil));if got:=objectEvidence(ctx,Plan{},Hit{Title:tc.title,Snippet:tc.snippet},Presentation{});got!=tc.want{t.Fatal(tc,got)}}
}
func TestRejectIrrelevantFirstProbe(t *testing.T){
 q:="купить квартиру"
 got,e:=searchWebQuery(context.Background(),q,func(context.Context,string)([]Hit,error){return []Hit{{Title:"Купить автомобиль"}},nil},nil)
 if e!=nil||len(got.Hits)!=0{t.Fatal(got,e)}
}
