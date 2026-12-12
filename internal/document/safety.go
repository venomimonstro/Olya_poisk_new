package document

import "strings"

// RestrictedOffer is a deliberately narrow, local moderation heuristic.
// It identifies overt commercial offers, not discussion of controlled
// substances, treatment, prevention, law or news. It is not a legal registry.
func RestrictedOffer(title,headings,body string) bool {
 headings = strings.Join([]string{title,headings}," ")
 h:=qualityWords(headings)
 substances:=[]string{"героин","героина","кокаин","кокаина","мефедрон","мефедрона","гашиш","гашиша","метамфетамин","мдма","mdma","heroin","cocaine","mephedrone"}
 commercial:=[]string{"купить","продажа","заказать","buy","order"}
 educational:=[]string{"зависимость","лечение","профилактика","запрещено","нельзя","ответственность","опасность","задержали","предупреждение","prevention","treatment","illegal"}
 if qualityHas(h,educational)||!qualityHas(h,substances)||!qualityHas(h,commercial){return false}
 // A second commercial signal in the extracted content is required.
 text:=qualityWords(body)
 return qualityHas(text,substances)&&qualityHas(text,[]string{"купить","заказать","доставка","оплата","цена","в наличии","buy","order","delivery","price"})
}

// AdultMedia detects explicit promotional titles, not medical, educational
// or news discussion of sexuality. This is a family-safe product rule,
// not a determination of illegality. No single broad keyword is sufficient.
func AdultMedia(title,headings string)bool{
 t:=qualityWords(title+" "+headings)
 if !qualityHas(t,[]string{"порно видео","порно онлайн","порновидео","порнографические фильмы","adult videos","porn videos","watch porn"}){return false}
 if qualityHas(t,[]string{"закон","запрет","запрещено","блокировка","вред","исследование","профилактика","жалоба","ответственность","лечение","news","law","research","prevention","report"}){return false}
 return qualityHas(t,[]string{"смотреть","онлайн","бесплатно","скачать","видео","фильмы","watch","free","videos"})
}
func SafetyReason(title,headings,body string)QualityReason{
 if AdultMedia(title,headings)||AdultLanding(title,headings,body){return QualityAdultMedia}
 if RestrictedOffer(title,headings,body){return QualityRestrictedOffer}
 if UnsafeCommercial(title,headings,body){return QualityUnsafeCommercial}
 return QualityOK
}

 // UnsafeCommercial is a conservative local family-safe / anti-fraud
 // policy, not a legal ruling. Require a specific offer in the title or
 // headings and corroboration in the extracted text. Never classify a
 // generic news, law, security or health topic solely by vocabulary.
func UnsafeCommercial(title,headings,body string)bool{
 h:=qualityWords(title+" "+headings)
 if qualityHas(h,[]string{"закон","закона","запрет","запрещено","ответственность","профилактика","лечение","расследование","предупреждение","как распознать","как защититься","полиция","задержали","новости","обзор законодательства","news","prevention","warning"}){return false}
 groups:=[][]string{
  {"поддельный паспорт","поддельные паспорта","поддельные документы","фальшивые документы","поддельный диплом","поддельные дипломы"},
  {"взлом аккаунта на заказ","взлом аккаунтов на заказ","продажа украденных данных","купить украденные данные"},
  {"интим услуги","интимные услуги","эскорт услуги","секс услуги"},
  {"онлайн казино","игровые автоматы онлайн","casino online","online casino"},
 }
 matched:=false
 for _,g:=range groups{if qualityHas(h,g){matched=true;break}}
 if !matched{return false}
 return qualityHas(qualityWords(body),[]string{"купить","заказать","оплата","цена","доставка","записаться","депозит","пополнить счет","играть на деньги","бонус за регистрацию","buy","order","deposit","play for money"})
}

// DoorwaySpam requires two independent repetition indicators, and never
// rejects ordinary short product listings or repeated sitewide navigation.
func DoorwaySpam(p Prepared)bool{
 if KeywordListTitle(p.Title){return true}
 if p.SchemaTypes&(SchemaProduct|SchemaArticle|SchemaService|SchemaLocalBusiness)!=0||p.TokenCount<100||p.Profile.Flags&QualityRepetitive==0{return false}
 words:=strings.Fields(qualityWords(p.Title))
 if len(words)<8{return false}
 counts:=map[string]int{}
 for _,w:=range words{if len([]rune(w))>=3{counts[w]++}}
 for _,n:=range counts{if n>=4&&n*2>=len(words){return true}}
 return false
}

 // Broader landing-page evidence requires both title and body signals.
 // A generic 18+ marker, health information, or a product code alone is neutral.
func AdultLanding(title,headings,body string)bool{
 h:=qualityWords(title+" "+headings)
 if !qualityHas(h,[]string{"порно","порнография","порнографический","porn","pornography","porno"}){return false}
 if qualityHas(h,[]string{"закон","запрет","запрещено","блокировка","вред","исследование","профилактика","жалоба","ответственность","лечение","новости","news","law","research","prevention","report"}){return false}
 text:=qualityWords(body)
 return qualityHas(text,[]string{"порно видео","порно онлайн","порновидео","porn videos","watch porn","adult videos"})&&qualityHas(text,[]string{"смотреть","бесплатно","онлайн","скачать","watch","free","stream"})
}
