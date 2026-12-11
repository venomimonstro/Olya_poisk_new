package document
import("strings";"testing")
func TestUnsafeCommercial(t *testing.T){
 for _,v:=range []struct{title,body string;want bool}{
 {"Поддельные документы","Заказать, цена",true},
 {"Онлайн казино","Бонус за регистрацию",true},
 {"Интимные услуги","Записаться, цена",true},
 {"Как распознать поддельные документы","Заказать проверку, цена",false},
 {"Новости: онлайн казино","Бонус за регистрацию",false},
 {"Купить компьютер","Цена и доставка",false},
 }{if got:=UnsafeCommercial(v.title,"",v.body);got!=v.want{t.Fatal(v.title,got)}}
}
func TestDoorwaySpamPrecision(t *testing.T){
 p,e:=Prepare(Input{Title:strings.Repeat("ремонт ",10),Body:strings.Repeat("ремонт дешево ",100)})
 if e!=nil||EvaluateQuality(p)!=QualityDoorwaySpam{t.Fatal(e,p.Profile)}
 p,e=Prepare(Input{Title:"Ремонт компьютеров в Москве",Body:strings.Repeat("ремонт дешево ",100)})
 if e!=nil||DoorwaySpam(p){t.Fatal("ordinary title rejected",e)}
 p,e=Prepare(Input{Title:strings.Repeat("товар ",10),Body:strings.Repeat("товар цена ",100),SchemaTypes:SchemaProduct})
 if e!=nil||DoorwaySpam(p){t.Fatal("product rejected",e)}
}
