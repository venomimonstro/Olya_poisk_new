package search
import("context";"testing")
type presentationStub map[Revision]Presentation
func(s presentationStub)Load(_ context.Context,_ []Revision)(map[Revision]Presentation,error){return s,nil}
func TestTopicalResultsExcludeLegacyNavigation(t *testing.T){
 p,_:=Parse("bmw x5")
 a:=Hit{DocumentID:1,RevisionID:11,Title:"Автомобильные новости",Snippet:"Новости Статьи Каталог Контакты Подписка Инвестиции Мероприятия Недвижимость"}
 b:=Hit{DocumentID:2,RevisionID:12,Title:"BMW X5 — обзор"}
 e:=Engine{presentation:presentationStub{Revision{DocumentID:1,RevisionID:11}:Presentation{Title:a.Title,Snippet:a.Snippet},Revision{DocumentID:2,RevisionID:12}:Presentation{Title:b.Title,Description:"BMW X5: обзор автомобиля, характеристики и особенности эксплуатации."}}}
 got:=e.rerankPresentation(context.Background(),p,[]scored{{a,1},{b,.8}})
 if len(got)!=1||got[0].hit.DocumentID!=2{t.Fatal(got)}
 // Still clear navigation snippets on a genuinely topical result.
 b.Snippet=a.Snippet
 clean:=choosePresentation(b,Presentation{Title:b.Title,Snippet:b.Snippet},p)
 if clean.Snippet!=""{t.Fatal("navigation snippet retained",clean)}
}
