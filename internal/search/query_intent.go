package search

import (
 "context"
 "net/url"
 "strings"
 "unicode"
)

type queryIntent uint8
const (
 intentUnknown queryIntent=iota
 intentInformation
 intentPurchase
 intentRental
 intentLocal
 intentNavigation
)
type webIntentKey struct{}
type originalTermsKey struct{}

func containsConstraint(raw string)bool{
 for _,w:=range rankTokens(raw){switch w{case "без","кроме","исключая","не","not","without","except":return true}}
 return false
}
func classifyIntent(raw string)queryIntent{
 tokens:=rankTokens(raw);if len(tokens)==0{return intentUnknown}
 buy,rent,local,nav,weakInfo,strongInfo:=false,false,false,false,false,false
 for _,w:=range tokens{
  switch w{
  case "как","почему","зачем","когда","инструкция","сравнение","обзор","характеристики","отзывы","выбрать","выбор":strongInfo=true
  case "какой","какое","какая","какие","лучше":weakInfo=true
  case "купить","куплю","покупка","продажа","цена","цены","стоимость","заказать","buy","price":buy=true
  case "аренда","арендовать","снять","прокат","rent":rent=true
  case "рядом","поблизости","адрес","адреса","контакты","режим","расписание":local=true
  case "официальный","официальная","вход","личный","кабинет":nav=true
  }
 }
 for i,w:=range tokens{if i+1<len(tokens)&&w=="что"&&tokens[i+1]=="такое"{strongInfo=true};if i+1<len(tokens)&&w=="где"&&tokens[i+1]=="находится"{local=true}}
 if len(tokens)>1&&strongInfo{return intentInformation}
 if rent{return intentRental}
 if buy{return intentPurchase}
 if nav{return intentNavigation}
 if local{return intentLocal}
 if len(tokens)>1&&weakInfo{return intentInformation}
 return intentUnknown
}
func knownObject(words []string)bool{
 for _,w:=range words{if objectFamily(w)!=nil||canonicalCarBrand(w)!=""||strings.IndexFunc(w,unicode.IsDigit)>=0&&strings.IndexFunc(w,unicode.IsLetter)>=0{return true}}
 return false
}
// All original content terms remain in the soft ranking context, including
// terms discarded by conversational or intent-only recovery. Region hints
// and transaction verbs are ranked separately, never counted as objects.
func originalTerms(raw string,l *Lexicon)[]string{
 if containsConstraint(raw){return nil}
 var out []string
 for _,w:=range rankTokens(raw){
  if len(out)>=12{break}
  if queryNoise[w]||intentWord(w){continue}
  if queryRegion(Plan{Branches:[][]Term{{{Text:w}}}})!=""{continue}
  switch w{case "выбрать","выбор","обзор","сравнение","характеристики","отзывы","инструкция","адрес","контакты","официальный":continue}
  out=append(out,identityToken(w))
 }
 return uniqueWebWords(out)
}
func visibleTerms(h Hit,m Presentation)[]string{
 path:="";if u,e:=url.Parse(h.URL);e==nil{path=u.Path}
 return rankTokens(h.Title+" "+m.Title+" "+m.Headings+" "+path)
}
func originalCoverageWeight(ctx context.Context,h Hit,m Presentation)float64{
 terms,_:=ctx.Value(originalTermsKey{}).([]string);if len(terms)==0{return 1}
 // No penalty for ordinary morphology outside known families: the backend
 // has Russian stemming. Reward only observed positive evidence.
 wanted:=map[string]bool{};for _,w:=range terms{wanted[w]=true}
 words:=visibleTerms(h,m)
 for i,w:=range words{if a:=brandAliases[w];a!=""{words[i]=a}else{words[i]=normalizeModel(w)}}
 return 1+.8*objectCoverage(wanted,words)
}
func intentEvidence(ctx context.Context,h Hit,m Presentation)float64{
 intent,_:=ctx.Value(webIntentKey{}).(queryIntent)
 if intent==intentUnknown||intent==intentInformation{return 1}
 words:=visibleTerms(h,m)
 buy,rent,local,guide,nav:=false,false,false,false,false
 for _,w:=range words{
  switch w{
  case "купить","продажа","цена","цены","стоимость","заказать","catalog","product","products","sale","buy","price":buy=true
  case "аренда","аренду","аренды","снять","прокат","rent","rental":rent=true
  case "контакты","адрес","адреса","contacts","contact","режим","телефон":local=true
  case "обзор","обзоры","инструкция","статья","review","reviews","article","articles","blog":guide=true
  case "официальный","официальная","official","вход","login":nav=true
  }
 }
 switch intent{
 case intentPurchase:if buy{return 1.6};if rent||guide{return .75}
 case intentRental:if rent{return 1.8};if buy{return .7}
 case intentLocal:if local{return 1.5}
 case intentNavigation:if nav{return 1.4};if u,e:=url.Parse(h.URL);e==nil&&(u.Path==""||u.Path=="/"){return 1.2}
 }
 return 1
}
