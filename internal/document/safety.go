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
