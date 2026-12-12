package search

import (
 "context"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)

// Natural-language assistance is exclusive to anonymous web search.
// Quoted, site-scoped, excluded and explicitly exact queries are not rewritten.
func plainWeb(raw string)bool{
 if !utf8.ValidString(raw)||len(raw)>1024||utf8.RuneCountInString(raw)>256{return false}
 if strings.ContainsAny(raw,"\"=:")||strings.Contains(raw,"/")||strings.Contains(raw,"\\"){return false}
 for _,w:=range strings.Fields(raw){if w=="OR"||strings.HasPrefix(w,"-"){return false}}
 return true
}
func ParseWeb(raw string)(Plan,error){
 p,e:=Parse(raw);if e==nil||!plainWeb(raw){return p,e}
 tokens:=rankTokens(raw);if len(tokens)==0{return Plan{},ErrQuery}
 tokens=uniqueWebWords(tokens);if len(tokens)>24{return Plan{},ErrQuery}
 return Parse(strings.Join(tokens," "))
}
var queryNoise=map[string]bool{"как":true,"какой":true,"какая":true,"какие":true,"какое":true,"который":true,"что":true,"где":true,"почему":true,"чем":true,"мне":true,"можно":true,"ли":true,"нужно":true,"пожалуйста":true,"подскажи":true,"расскажи":true,"найди":true,"и":true,"или":true,"в":true,"на":true,"для":true,"по":true,"из":true,"с":true,"у":true,"это":true,"самый":true,"лучше":true,"лучший":true,"лучшие":true,"стоит":true}
var brandAliases=map[string]string{"авито":"avito","озон":"ozon","вайлдберриз":"wildberries","яндекс":"yandex","гугл":"google","вконтакте":"vk","бмв":"bmw","бмве":"bmw","мерседес":"mercedes","мерс":"mercedes","тойота":"toyota","тоета":"toyota","хендай":"hyundai","хундай":"hyundai","киа":"kia","ауди":"audi","фольксваген":"volkswagen","шкода":"skoda","ниссан":"nissan","хонда":"honda","мазда":"mazda","айфон":"iphone","самсунг":"samsung","сяоми":"xiaomi"}
func uniqueWebWords(words []string)[]string{seen:=map[string]bool{};out:=make([]string,0,len(words));for _,w:=range words{if w!=""&&!seen[w]{seen[w]=true;out=append(out,w)}};return out}
func informational(raw string)bool{return classifyIntent(raw)==intentInformation}
type intentKey struct{}
func commercialWeight(ctx context.Context)float64{if v,_:=ctx.Value(intentKey{}).(bool);v{return 0};return 1}
func informationWeight(ctx context.Context,h Hit)float64{
 if commercialWeight(ctx)!=0{return 1}
 text:=strings.ToLower(h.Title+" "+h.URL)
 for _,v:=range []string{"как ","выбор","выбрать","обзор","сравнен","рейтинг","совет","рекомендац","инструкц","характеристик","отзывы","/article","/review","/blog"}{if strings.Contains(text,v){return 2.4}}
 for _,v:=range []string{"купить","продажа","автосалон","в наличии","/catalog","/cars"}{if strings.Contains(text,v){return .55}}
 return 1
}
func correctWebToken(w string,l *Lexicon)string{
 if a:=brandAliases[w];a!=""{return a}
 if a:=bmwTypo(w);a!=""{return a}
 if topicWord(w)!=""||intentWord(w){return w}
 // Preserve numbers and normalize common Cyrillic look-alike model letters only
 // inside identifiers. Never guess a model number or replace one digit.
 digit:=false;for _,r:=range w{if unicode.IsDigit(r){digit=true}}
 if digit{return strings.Map(func(r rune)rune{switch r{case 'х':return 'x';case 'а':return 'a';case 'с':return 'c';case 'е':return 'e';case 'м':return 'm';case 'о':return 'o';case 'р':return 'p';case 'т':return 't';case 'к':return 'k';case 'в':return 'b';case 'н':return 'h'};return r},w)}
 if l==nil{l=baselineLexicon};if l.known[w]{return w}
 if v:=l.typo([]string{w});v!=""{return v}
 if ws,latin,ok:=correctionWords(w);ok{
  v:=layoutWords(ws,latin);if l.known[v]{return v};if a:=brandAliases[v];a!=""{return a}
  if latin{v=transliterate(ws);if l.known[v]{return v}}
 }
 if v:=l.secondEdit(w);v!=""{return v}
 return w
}
// Retrieval probes must be derivable from the user's terms. In particular
// never insert "выбор", "обзор" or another invented topic to obtain a hit.
func webVariants(raw string,l *Lexicon)[]string{
 if !plainWeb(raw)||containsConstraint(raw){return []string{raw}}
 tokens:=rankTokens(raw);if len(tokens)==0{return []string{raw}}
 out:=make([]string,0,5);seen:=map[cacheKey]bool{}
 add:=func(v string){if v==""||len(out)>=5{return};if p,e:=Parse(v);e==nil{key:=candidateKey(p);if !seen[key]{seen[key]=true;out=append(out,v)}}}
 if _,err:=Parse(raw);err==nil{add(raw)}else{add(strings.Join(tokens," "))}
 // Preserve literal content words first. Corrected terms are used only on
 // an alternative probe, not as evidence required of the original result.
 corrected:=make([]string,0,len(tokens));budget:=8
 for _,w:=range tokens{
  if budget>0&&!queryNoise[w]{corrected=append(corrected,correctWebToken(w,l));budget--}else{corrected=append(corrected,w)}
 }
 core:=func(words []string)[]string{
  var v []string
  info:=informational(raw)
  for _,w:=range words{
   if queryNoise[w]||w=="такое"&&info{continue}
   if info&&(w=="купить"||w=="куплю"||w=="покупка"||w=="покупать"){continue}
   v=append(v,w)
  }
  return uniqueWebWords(v)
 }
 literal,fixed:=core(tokens),core(corrected)
 add(strings.Join(literal," "))
 add(strings.Join(fixed," "))
 // An exact curated synonym can use the remaining probe instead of
 // spending it on an otherwise redundant conversational formulation.
 if l==nil{l=baselineLexicon}
 if synonym:=l.synonym(literal);synonym!=""{add(synonym)}
 if classifyIntent(raw)==intentPurchase&&knownObject(fixed){
  var required []string;for _,w:=range fixed{if !intentWord(w){required=append(required,w)}}
  add(strings.Join(required," "))
 }
 add(strings.Join(corrected," "))
 // An explicitly curated synonym or layout repair is a last optional probe.
 // Never remove a substantive word merely because it prevented a match.
 for _,v:=range l.corrections(raw){add(v)}
 if len(out)==0{return []string{raw}}
 return out
}
func searchWebQuery(ctx context.Context,raw string,run func(context.Context,string)([]Hit,error),l *Lexicon)(SearchResult,error){
 ctx,cancel:=context.WithTimeout(ctx,750*time.Millisecond);defer cancel()
 if plainWeb(raw){
  intent:=classifyIntent(raw);if intent==intentInformation{ctx=context.WithValue(ctx,intentKey{},true)}
  ctx=context.WithValue(ctx,webIntentKey{},intent)
  if nav:=navigationQuery(raw);nav!=""{ctx=context.WithValue(ctx,navigationKey{},nav)}
  ctx=context.WithValue(ctx,originalTermsKey{},originalTerms(raw,l))
 }
 variants:=webVariants(raw,l)
 
 // Only curated equivalent brand spellings may broaden a plain query.
 // Try both spellings in one bounded plan, then keep the literal fallback.
 alias:=bmwAliasPlan(raw,l);if alias==""{alias=equivalentBrandPlan(raw,l)};if alias!=""{variants=append([]string{alias},variants...)}
 
 if brand:=navigationQuery(raw);brand!=""{host:=navigationHost(brand);if host!=""&&alias!=""{variants=append([]string{variants[0],brand+" site:"+host,brand+" site:www."+host},variants[1:]...)}}
 var firstErr error
 var navFallback *SearchResult
 for i,q:=range variants{
  if i>=3{break}
  deadline,_:=ctx.Deadline();if i>0&&time.Until(deadline)<150*time.Millisecond{break}
  probe:=ctx
  if plainWeb(raw){req:=objectRequirements(raw,l);if q!=raw{req=mergeObjectRequirements(req,objectRequirements(q,l))};probe=context.WithValue(ctx,objectKey{},req)}
  hits,e:=run(probe,q);if e!=nil{if !plainWeb(raw)||containsConstraint(raw){return SearchResult{},e};if firstErr==nil{firstErr=e};continue}
  if len(hits)>0{
   if plainWeb(raw){if verified,_:=ctx.Value(engineObjectGateKey{}).(bool);!verified{hits=filterObjectHits(probe,hits);if len(hits)==0{continue}}}
   out:=SearchResult{Hits:hits}
   if navigationQuery(raw)!=""{ /* equivalent brand spelling is not a correction */ }else if q==alias{if ws:=rankTokens(raw);len(ws)>0&&bmwTypo(ws[0])=="bmw"{out.Suggestion=strings.Split(alias," OR ")[0]}}else if strings.TrimSpace(q)!=strings.TrimSpace(raw){out.Suggestion=q}
   if brand:=navigationQuery(raw);brand!=""{found:=false;for _,h:=range hits{if officialHost(brand,h.Host){found=true;break}};if !found{if navFallback==nil{navFallback=&out};continue}}
   return out,nil
  }
 }
 if navFallback!=nil{return *navFallback,nil}
 if firstErr!=nil{return SearchResult{},firstErr}
 return SearchResult{},nil
}

// ProductIntent deliberately avoids informational questions and strict operators.
func ProductIntent(raw string)bool{
 if !plainWeb(raw)||informational(raw)||containsConstraint(raw)||navigationQuery(raw)!=""{return false}
 if in:=classifyIntent(raw);in==intentRental||in==intentLocal||in==intentNavigation{return false}
 for _,w:=range rankTokens(raw){if topicWord(w)=="realestate"{return false}}
 w:=rankTokens(raw);return len(w)>0&&len(w)<=8
}
func ProductQuery(raw string)string{return productQueryWithLexicon(raw,nil)}
func productQueryWithLexicon(raw string,l *Lexicon)string{
 if !plainWeb(raw){return ""}
 var out []string
 tokens:=rankTokens(raw)
 for i,w:=range tokens{if i+1<len(tokens)&&(w=="санкт"&&strings.HasPrefix(tokens[i+1],"петербург")||w=="нижний"&&strings.HasPrefix(tokens[i+1],"новгород")||w=="нижнем"&&strings.HasPrefix(tokens[i+1],"новгород")){continue};if i>0&&(strings.HasPrefix(w,"новгород")&&(tokens[i-1]=="нижний"||tokens[i-1]=="нижнем")||w=="дону"&&i>1&&tokens[i-1]=="на"&&strings.HasPrefix(tokens[i-2],"ростов")){continue};w=correctWebToken(w,l);switch w{case "купить","куплю","цена","цены","стоимость","продажа","заказать","недорого","дешево","дёшево","buy","price":continue}
  if queryNoise[w]||queryRegion(Plan{Branches:[][]Term{{{Text:w}}}})!=""{continue};out=append(out,w)
 }
 return strings.Join(uniqueWebWords(out)," ")
}

// Only Engine.SearchPage may assert that its own retrieval pipeline already
// performed object validation, including authoritative heading metadata.
type engineObjectGateKey struct{}
