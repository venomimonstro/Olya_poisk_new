package search
import "testing"
func TestAuditTopicGate(t *testing.T){
 for _,tc:=range []struct{q,bad,good string}{
 {"что такое инфляция","Штраф за езду без ОСАГО","Инфляция: причины роста цен"},
 {"университеты Москвы","Купить Geely в Москве","Университет Москвы"},
 {"работа маркетолог Москва","Купить Haval в Москве","Работа маркетологом в Москве"},
 {"как решить квадратное уравнение","Опыт владения ВАЗ","Как решить квадратное уравнение"},
 {"купить iPhone 15 Pro","iPhone 150 Pro","iPhone 15 Pro в наличии"},
 {"купить квартиру","Продажа автомобилей","Продажа квартир"},
 {"как измерить давление","Продажа Belgee","Как измерить давление"},
 }{
 p,e:=ParseWeb(tc.q);if e!=nil{t.Fatal(e)}
 if topicalEvidence(p,Hit{Title:tc.bad},Presentation{}){t.Fatal("wrong topic",tc.q)}
 if !topicalEvidence(p,Hit{Title:tc.good},Presentation{}){t.Fatal("lost topic",tc.q)}
 }
}
func TestTopicGateDoesNotTrustDescriptionAlone(t *testing.T){
 p,_:=Parse("инфляция")
 if topicalEvidence(p,Hit{Title:"Автосалон"},Presentation{Description:"Инфляция"}){t.Fatal("description-only match")}
}

func TestTopicGateSubstantiveHeading(t *testing.T){
 p,_:=Parse("купить квартиру")
 m:=Presentation{Title:"Предложения",Headings:"Квартиры в продаже | Условия покупки"}
 if !topicalEvidence(p,Hit{Title:"Предложения"},m){t.Fatal("real heading lost")}
 if topicalEvidence(p,Hit{Title:"Автомобильные новости"},Presentation{Headings:"Квартиры в продаже"}){t.Fatal("unrelated title rescued")}
 if topicalEvidence(p,Hit{Title:"Предложения"},Presentation{Headings:"Квартиры | Контакты"}){t.Fatal("menu item rescued")}
 q,_:=Parse("bmw x5")
 if topicalEvidence(q,Hit{Title:"Новости"},Presentation{Headings:"BMW автомобили | Модель X5"}){t.Fatal("disjoint headings treated as one")}
 if !topicalEvidence(q,Hit{Title:"Предложения"},Presentation{Headings:"BMW X5 в наличии"}){t.Fatal("complete heading lost")}
}
