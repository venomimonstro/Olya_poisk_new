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
 if AdultMedia(title,headings){return QualityAdultMedia}
 if RestrictedOffer(title,headings,body){return QualityRestrictedOffer}
 return QualityOK
}
