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

func TestObjectHeadingEvidenceNotLost(t *testing.T){
 h:=Hit{DocumentID:1,RevisionID:11,SiteID:1,Host:"one.example",URL:"https://one.example/list",Title:"Предложения",Snippet:"Актуальные предложения"}
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return []Hit{h},nil}),rankRegistry(t,h),1)
 e.SetPresentationSource(presentationStub{Revision{DocumentID:1,RevisionID:11}:Presentation{Title:h.Title,Headings:"Квартиры в продаже | Условия покупки",Snippet:h.Snippet}})
 p,err:=e.SearchPage(context.Background(),"купить квартиру",1)
 if err!=nil||len(p.Hits)!=1{t.Fatal(p,err)}
}
func TestModelIdentifierStillRequired(t *testing.T){
 ctx:=context.WithValue(context.Background(),objectKey{},objectRequirements("test1",nil))
 if objectEvidence(ctx,Plan{},Hit{Title:"test"},Presentation{}){t.Fatal("missing identifier accepted")}
 if !objectEvidence(ctx,Plan{},Hit{Title:"test1"},Presentation{}){t.Fatal("matching identifier rejected")}
}

func TestBrandIdentityAcrossRecovery(t *testing.T){
 for _,tc:=range []struct{q,title string;want bool}{
 {"купить BMW X5","Mercedes X5",false},
 {"купить BMW X5","БМВ Х5 — продажа",true},
 {"купить Toyota","Продажа BMW",false},
 {"купить тойота","Toyota — предложения",true},
 {"купить BMW X5","BMW X3",false},
 }{
 ctx:=context.WithValue(context.Background(),objectKey{},objectRequirements(tc.q,nil))
 if got:=objectEvidence(ctx,Plan{},Hit{Title:tc.title},Presentation{});got!=tc.want{t.Fatal(tc,got)}
 }
}
func TestEndToEndObjectGateWithCache(t *testing.T){
 good:=rankHit(1,1,"homes.example","Продажа квартир")
 wrong:=rankHit(2,2,"cars.example","Купить автомобиль")
 calls:=0
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){calls++;return []Hit{wrong,good},nil}),rankRegistry(t,good,wrong),1)
 for i:=0;i<2;i++{p,err:=e.SearchPage(context.Background(),"купить квартиру",1);if err!=nil||len(p.Hits)!=1||p.Hits[0].DocumentID!=good.DocumentID{t.Fatal(p,err)}}
 if calls!=1{t.Fatal("cache missed",calls)}
}
