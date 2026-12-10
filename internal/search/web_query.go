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
var brandAliases=map[string]string{"бмв":"bmw","бмве":"bmw","мерседес":"mercedes","мерс":"mercedes","тойота":"toyota","тоета":"toyota","хендай":"hyundai","хундай":"hyundai","киа":"kia","ауди":"audi","фольксваген":"volkswagen","шкода":"skoda","ниссан":"nissan","хонда":"honda","мазда":"mazda","айфон":"iphone","самсунг":"samsung","сяоми":"xiaomi"}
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
func webVariants(raw string,l *Lexicon)[]string{
 if !plainWeb(raw)||containsConstraint(raw){return []string{raw}}
 tokens:=rankTokens(raw);if len(tokens)==0{return []string{raw}}
 out:=make([]string,0,5);seen:=map[cacheKey]bool{}
 add:=func(v string){if v==""||len(out)>=5{return};if p,e:=Parse(v);e==nil{key:=candidateKey(p);if !seen[key]{seen[key]=true;out=append(out,v)}}}
 original:=strings.Join(tokens," ")
 corrected:=make([]string,0,len(tokens));correctionBudget:=8;for _,v:=range tokens{if correctionBudget>0{fixed:=correctWebToken(v,l);if fixed!=v||!queryNoise[v]{correctionBudget--};corrected=append(corrected,fixed)}else{corrected=append(corrected,v)}}
 core:=make([]string,0,len(tokens));info:=informational(raw)
 for _,v:=range corrected{
  if queryNoise[v]{continue}
  if info&&(v=="купить"||v=="куплю"||v=="покупка"||v=="покупать"){continue}
  core=append(core,v)
 }
 core=uniqueWebWords(core)
 if info&&len(core)>0{
  // Keep the topic, not the conversational wrapper. An article-oriented
  // retrieval can still fall back to the topic if no guide exists.
  topic:=strings.Join(core," ")
  guide:=false;for _,w:=range core{switch w{case "выбор","выбрать","обзор","сравнение","рейтинг","инструкция","характеристики","отзывы":guide=true}}
  if !guide&&len(core)<=5{add(topic+" выбор");add(topic+" обзор")}
  add(topic)
 }
 if _,err:=Parse(raw);err==nil{add(raw)}else{add(original)};add(strings.Join(corrected," "))
 if len(core)>0{add(strings.Join(core," "))}
 if len(core)>=2&&classifyIntent(raw)==intentPurchase&&knownObject(core){
  // Relax the transaction verb only; preserve every object, model, number,
  // region and condition. The original intent still drives reranking.
  var required []string;for _,w:=range core{if !intentWord(w){required=append(required,w)}};if len(required)>0{add(strings.Join(required," "))}
 }
 if len(core)>=3{for i,w:=range core{if len(out)>=5{break};if _,ok:=brandAliases[w];ok{continue};if strings.IndexFunc(w,unicode.IsDigit)>=0{continue};switch w{case "выбрать","выбор","обзор","стоимость","купить","заказать","лучший":default:continue};relaxed:=append([]string{},core[:i]...);relaxed=append(relaxed,core[i+1:]...);add(strings.Join(relaxed," "))}}
 for _,v:=range l.corrections(raw){add(v)}
 if len(out)==0{return []string{raw}}
 return out
}
func searchWebQuery(ctx context.Context,raw string,run func(context.Context,string)([]Hit,error),l *Lexicon)(SearchResult,error){
 ctx,cancel:=context.WithTimeout(ctx,750*time.Millisecond);defer cancel()
 if plainWeb(raw){
  intent:=classifyIntent(raw);if intent==intentInformation{ctx=context.WithValue(ctx,intentKey{},true)}
  ctx=context.WithValue(ctx,webIntentKey{},intent)
  ctx=context.WithValue(ctx,objectKey{},objectRequirements(raw,l))
  ctx=context.WithValue(ctx,originalTermsKey{},originalTerms(raw,l))
 }
 variants:=webVariants(raw,l)
 var firstErr error;successful:=false
 for i,q:=range variants{
  if i>=3{break}
  deadline,_:=ctx.Deadline();if i>0&&time.Until(deadline)<150*time.Millisecond{break}
  hits,e:=run(ctx,q);if e!=nil{if i==0&&q==raw{return SearchResult{},e};if firstErr==nil{firstErr=e};continue};successful=true
  if len(hits)>0{
   if plainWeb(raw){if verified,_:=ctx.Value(engineObjectGateKey{}).(bool);!verified{hits=filterObjectHits(ctx,hits);if len(hits)==0{continue}}}
   out:=SearchResult{Hits:hits}
   if strings.TrimSpace(q)!=strings.TrimSpace(raw){out.Suggestion=q}
   return out,nil
  }
 }
 if !successful&&firstErr!=nil{return SearchResult{},firstErr}
 return SearchResult{},nil
}

// ProductIntent deliberately avoids informational questions and strict operators.
func ProductIntent(raw string)bool{
 if !plainWeb(raw)||informational(raw)||containsConstraint(raw){return false}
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
