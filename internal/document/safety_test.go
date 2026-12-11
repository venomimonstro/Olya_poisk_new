package document

import "testing"

func TestRestrictedOfferPrecision(t *testing.T){
 for _,v:=range []struct{title,body string;want bool}{
  {"Продажа героина","Героин. Цена, доставка.",true},
  {"Купить мефедрон","Мефедрон. Заказать.",true},
  {"Лечение зависимости от героина","Героин: профилактика и лечение.",false},
  {"Почему купить кокаин нельзя","Кокаин, цена, доставка.",false},
  {"Купить детские игрушки","Доставка, оплата, цена.",false},
  {"Купить кокаин","История запрета и медицина.",false},
 }{if got:=RestrictedOffer(v.title,"",v.body);got!=v.want{t.Fatal(v.title,got)}}
}

func TestAdultMediaPrecision(t *testing.T){
 for _,v:=range []struct{title string;want bool}{
  {"Горячее порно видео, смотреть онлайн",true},
  {"Watch porn videos",true},
  {"Новости: запрет порно видео",false},
  {"Профилактика заболеваний, половое воспитание",false},
  {"Влияние порно видео: исследование",false},
  {"Видеокамеры и фильмы",false},
 }{if got:=AdultMedia(v.title,"");got!=v.want{t.Fatal(v.title,got)}}
}
