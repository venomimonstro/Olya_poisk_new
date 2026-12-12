package search
import("context";"testing")
func TestR34CoherentEvidence(t *testing.T){
 p,e:=Parse("ремонт холодильников");if e!=nil{t.Fatal(e)}
 a:=Hit{Title:"Ремонт холодильников в Москве",URL:"https://example.org/repair"}
 b:=Hit{Title:"Ремонт автомобилей",Snippet:"Продажа холодильников",URL:"https://example.org/cars"}
 if coherentWeight(context.Background(),p,a,Presentation{})<=coherentWeight(context.Background(),p,b,Presentation{}){t.Fatal("split topic outranked coherent title")}
 if navigationQuery("официальный сайт Авито")!="avito"||navigationQuery("купить телефон авито")!=""{t.Fatal("navigation intent")}
}
