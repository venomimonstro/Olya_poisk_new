package search
import("context";"strings";"net/url";"github.com/venomimonstro/Olya_poisk_new/internal/document")
type navigationKey struct{}
var navigationDomains=map[string]string{"avito":"avito.ru","ozon":"ozon.ru","wildberries":"wildberries.ru","yandex":"yandex.ru","google":"google.com","vk":"vk.com","gosuslugi":"gosuslugi.ru","госуслуги":"gosuslugi.ru","сбербанк":"sberbank.ru","sberbank":"sberbank.ru"}
func navigationQuery(raw string)string{
 if !plainWeb(raw)||containsConstraint(raw){return ""}
 words:=rankTokens(raw);if len(words)==0||len(words)>5{return ""}
 brand:=""
 for _,w:=range words{switch w{case "официальный","официальная","сайт","вход","личный","кабинет":continue};id:=identityToken(w);if brand!=""||navigationDomains[id]==""{return ""};brand=id}
 return brand
}
func navigationHost(brand string)string{return navigationDomains[brand]}
func hostIdentity(host string)string{
 host=strings.TrimPrefix(strings.ToLower(host),"www.")
 labels:=strings.Split(host,".")
 if len(labels)==2{return labels[0]}
 return ""
}
func officialHost(brand,host string)bool{
 expected:=navigationHost(brand)
 return expected!=""&&(host==expected||strings.HasSuffix(host,"."+expected))
}
func navigationEvidence(ctx context.Context,h Hit,m Presentation)bool{
 brand,_:=ctx.Value(navigationKey{}).(string);if brand==""{return true}
 if officialHost(brand,h.Host){return true}
 // A third-party page must lead with the brand, or make it the substantive
 // subject of a concise title. A trailing keyword in an unrelated list fails.
 for _,title:=range []string{m.Title,h.Title}{
  if document.KeywordListTitle(title)||navigationNoise(title)||!usefulText(title,3,160){continue}
  words:=rankTokens(title);if len(words)==0||len(words)>24{continue}
  for i,w:=range words{
   if identityToken(w)!=brand{continue}
   if i==0{return true}
   if i<=4&&len(words)<=12{
    for _,v:=range words{switch v{case "обзор","отзывы","инструкция","приложение","сервис","площадка","маркетплейс","компания","история","как","что","работает","регистрация","вход":return true}}
   }
  }
 }
 return false
}
func navigationWeight(ctx context.Context,h Hit)float64{
 brand,_:=ctx.Value(navigationKey{}).(string);if !officialHost(brand,h.Host){return 1}
 if u,e:=url.Parse(h.URL);e==nil&&(u.Path==""||u.Path=="/"){return 100}
 return 20
}
