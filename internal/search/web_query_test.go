package search
import("context";"testing";"strings")
func TestNaturalWebQuery(t *testing.T){
 for _,tc:=range []struct{q,want string}{
 {"как купить авто какое авто лучше???","авто"},
 {"купть бмв х5","купить bmw x5"},
 {"ghbdtn","привет"},
 }{
  got,e:=searchWebQuery(context.Background(),tc.q,func(_ context.Context,q string)([]Hit,error){if q==tc.want{return []Hit{{Title:q}},nil};return nil,nil},nil)
  if e!=nil||len(got.Hits)!=1||got.Suggestion!=tc.want{t.Fatal(tc,got,e)}
 }
 for _,raw:=range []string{"site:example.org бмв","\"бмв\"","авто -кредит","=бмв","auto OR car"}{v:=webVariants(raw,nil);if len(v)!=1||v[0]!=raw{t.Fatal(raw,v)}}
 if ProductIntent("как купить авто какое авто лучше???")||!ProductIntent("купить bmw x5")||ProductQuery("купть бмв х5 Москва")!="bmw x5"{t.Fatal("product intent")}
 if !strings.Contains(ProductQuery("iphone 15 pro"),"15"){t.Fatal("model lost")}
 ctx:=context.WithValue(context.Background(),intentKey{},true)
 if informationWeight(ctx,Hit{Title:"Как выбрать автомобиль"})<=informationWeight(ctx,Hit{Title:"Купить автомобиль в автосалоне"}){t.Fatal("informational ranking")}
 if ProductQuery("BMW X5 Нижний Новгород")!="bmw x5"{t.Fatal("multiword region not removed")}
}
