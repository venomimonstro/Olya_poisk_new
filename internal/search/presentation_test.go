package search
import "testing"
func TestPresentationUsesActualHeadingAndDescription(t *testing.T){
 p,_:=Parse("bmw x5")
 h:=Hit{Title:"Автомобильные новости",Snippet:"Меню Новости Обзоры"}
 v:=Presentation{Title:h.Title,Headings:"Новости | BMW X5 — обзор модели | Контакты",Description:"BMW X5: характеристики двигателя, комплектации и обзор автомобиля.",Snippet:h.Snippet}
 got:=choosePresentation(h,v,p);if got.Title!="BMW X5 — обзор модели"||got.Snippet!=v.Description{t.Fatal(got)}
 v.Headings="Новости BMW X5 Контакты";if got=choosePresentation(h,v,p);got.Title!=h.Title{t.Fatal(got)}
 v.Headings="BMW X5";v.HeadingProfile="v1:1:0:0:0:0:0:0";if got=choosePresentation(h,v,p);got.Title!="BMW X5"{t.Fatal(got)}
}
