package search

import (
 "context"
 "net/url"
 "strings"
 "unicode"
 "unicode/utf8"
)

// Topic vocabulary is deliberately conservative. It is not a full Russian
// stemmer or a neural classifier. These aliases identify broad domains;
// exact entity families below additionally protect the requested object.
type objectKey struct{}
type objectRequirement struct{groups [][]string; models,brands []string; topic string}
var objectFamilies=[][]string{
 {"квартир","apartment","flat","апартамент"},
 {"автомобил","авто","машина","машину","машины","car","cars"},
 {"недвижимост","realty","realestate","real-estate"},
 {"ноутбук","laptop","notebook","лэптоп"},
 {"смартфон","smartphone","мобильник"},
 {"стоматолог","дантист","dentist"},
 {"холодильник","fridge","refrigerator"},
 {"ипотек","mortgage"},
 {"автосервис","авторемонт"},
 {"репетитор","tutor"},
 {"пылесос","vacuum"},
 {"велосипед","bicycle"},
 {"диван","sofa"},
 {"телевизор","television"},
 {"гостиниц","отел","hotel"},
 {"кроссовк","sneaker"},
 {"плать","dress"},
 {"стиральн","washing"},
 {"посудомоеч","dishwasher"},
 {"швейн","sewing"},
 {"телефон","phone"},
 {"новостро","жилой"},
}
func intentWord(w string)bool{
 switch w{case "купить","куплю","покупка","покупать","продажа","продать","цена","цены","стоимость","заказать","заказ","аренда","арендовать","снять","buy","sale","price","rent":return true}
 return false
}
func familyMatch(w,root string)bool{
 if w==root{return true}
 // Latin identifiers and short ambiguous tokens must be exact.
 if utf8.RuneCountInString(root)<4||!strings.ContainsAny(root,"абвгдеёжзийклмнопрстуфхцчшщъыьэюя"){return false}
 if root=="авто"{return strings.HasPrefix(w,"автомобил")}
 return strings.HasPrefix(w,root)
}
func objectFamily(w string)[]string{
 for _,family:=range objectFamilies{for _,root:=range family{if familyMatch(w,root){return family}}};return nil
}
func topicWord(w string)string{
 if canonicalCarBrand(w)!=""{return "auto"}
 for _,root:=range []string{"квартир","недвижимост","ипотек","новостро","апартамент"}{if familyMatch(w,root){return "realestate"}}
 for _,root:=range []string{"авто","автомобил","автосервис","автозапчаст","машина","машину","машины","bmw","mercedes","toyota","kia","audi","ford"}{if familyMatch(w,root){return "auto"}}
 if objectFamily(w)!=nil{return "other"}
 return ""
}
func objectRequirements(raw string,l *Lexicon)objectRequirement{
 var out objectRequirement
 if !plainWeb(raw)||containsConstraint(raw){return out}
 seen:=map[string]bool{}
 tokens:=rankTokens(raw)
 for i,w:=range tokens{
  if len(out.groups)>=8{break}
  if applianceMachine(tokens,i){continue}
  if queryNoise[w]||intentWord(w){continue}
  w=identityToken(w)
  if family:=objectFamily(w);family!=nil&&!seen[family[0]]{out.groups=append(out.groups,family);seen[family[0]]=true}
  if t:=topicWord(w);t=="auto"||t=="realestate"{if out.topic==""{out.topic=t}else if out.topic!=t{out.topic="mixed"}}
  if brand:=canonicalCarBrand(w);brand!=""&&!seen["brand:"+brand]{out.brands=append(out.brands,brand);seen["brand:"+brand]=true}
  if strings.IndexFunc(w,unicode.IsDigit)>=0&&strings.IndexFunc(w,unicode.IsLetter)>=0&&!seen[w]{out.models=append(out.models,w);seen[w]=true}
 }
 return out
}
func hasFamily(words,family []string)bool{
 for _,w:=range words{for _,root:=range family{if familyMatch(w,root){return true}}};return false
}
func objectCoverage(wanted map[string]bool,words []string)float64{
 if len(wanted)==0{return 0};n:=0
 for w:=range wanted{if family:=objectFamily(w);family!=nil&&hasFamily(words,family){n++;continue};for _,v:=range words{if w==v{n++;break}}}
 return float64(n)/float64(len(wanted))
}
func objectEvidence(ctx context.Context,p Plan,h Hit,m Presentation)bool{
 req,ok:=ctx.Value(objectKey{}).(objectRequirement);if !ok{return true}
 if len(req.groups)==0&&len(req.models)==0&&len(req.brands)==0&&req.topic==""{return true}
 route:="";if u,e:=url.Parse(h.URL);e==nil{route=u.Path}
 // Navigation snippets are not evidence. Category labels cannot alone
 // authorize a match, and unknown categories do not disqualify a page.
 snippet:=h.Snippet;if navigationNoise(snippet)||strings.Contains(snippet,"{{"){snippet=""}
 primary:=rankTokens(h.Title+" "+m.Title+" "+m.Headings+" "+route)
 description:=m.Description;if navigationNoise(description)||strings.Contains(description,"{{"){description=""}
 secondary:=rankTokens(description+" "+snippet)
 all:=append(append([]string{},primary...),secondary...)
 for _,family:=range req.groups{if !hasFamily(all,family){return false}}
 for _,brand:=range req.brands{found:=false;for _,w:=range all{if canonicalCarBrand(w)==brand{found=true;break}};if !found{return false}}
 for _,model:=range req.models{found:=false;for _,w:=range all{if normalizeModel(w)==model{found=true;break}};if !found{return false}}
 if req.topic=="realestate"||req.topic=="auto"{
  // A contradictory actual title cannot be rescued solely by unrelated
  // navigation headings. Mixed titles and neutral titles remain eligible.
  titleWords:=rankTokens(h.Title+" "+m.Title);titleWanted,titleConflict:=false,false
  for i,w:=range titleWords{if applianceMachine(titleWords,i){continue};t:=topicWord(w);if t==req.topic{titleWanted=true};if t=="realestate"&&req.topic=="auto"||t=="auto"&&req.topic=="realestate"{titleConflict=true}}
  if titleConflict&&!titleWanted{return false}
  wanted,conflict:=false,false
  for i,w:=range primary{if applianceMachine(primary,i){continue};t:=topicWord(w);if t==req.topic{wanted=true};if t=="realestate"&&req.topic=="auto"||t=="auto"&&req.topic=="realestate"{conflict=true}}
  if !wanted{
   for i,w:=range secondary{if applianceMachine(secondary,i){continue};if topicWord(w)==req.topic{wanted=true;break}}
   if !wanted||conflict{return false}
   if req.topic=="realestate"&&m.Category=="Авто и мото"||req.topic=="auto"&&m.Category=="Недвижимость"{return false}
  }
 }
 return true
}
func normalizeModel(w string)string{
 if strings.IndexFunc(w,unicode.IsDigit)<0{return w}
 return correctWebToken(w,nil)
}
func filterObjectCandidates(ctx context.Context,p Plan,in []scored)[]scored{
 // Presentation already checked headings if available. Here only check
 // candidates when the presentation source is absent or its fallback path
 // has not supplied evidence, using the visible hit.
 if _,ok:=ctx.Value(objectKey{}).(objectRequirement);!ok{return in}
 out:=in[:0];for _,v:=range in{if objectEvidence(ctx,p,v.hit,Presentation{}){out=append(out,v)}}
 return out
}
func filterObjectHits(ctx context.Context,in []Hit)[]Hit{
 out:=make([]Hit,0,len(in));for _,h:=range in{if objectEvidence(ctx,Plan{},h,Presentation{}){out=append(out,h)}};return out
}

func canonicalCarBrand(w string)string{
 if a:=brandAliases[w];a!=""{w=a}
 switch w{case "bmw","mercedes","toyota","volkswagen","hyundai","kia","audi","ford","nissan","honda","mazda","skoda","renault","peugeot","subaru","volvo","porsche","lexus","chery","geely","haval":return w}
 return ""
}

// "Стиральная машина" must not create an automotive object constraint.
// Only disambiguate a known adjacent appliance qualifier.
func applianceMachine(words []string,i int)bool{
 if i<0||i>=len(words)||!strings.HasPrefix(words[i],"машин"){return false}
 for _,j:=range []int{i-1,i+1}{
  if j<0||j>=len(words){continue}
  w:=words[j];if strings.HasPrefix(w,"стиральн")||strings.HasPrefix(w,"посудомоеч")||strings.HasPrefix(w,"швейн"){return true}
 }
 return false
}

// Identity normalization is not spelling correction. In particular, a valid
// rare word must not become a mandatory different entity on the original probe.
func identityToken(w string)string{
 if a:=brandAliases[w];a!=""{return a}
 return normalizeModel(w)
}
func mergeObjectRequirements(a,b objectRequirement)objectRequirement{
 for _,g:=range b.groups{found:=false;for _,v:=range a.groups{if v[0]==g[0]{found=true;break}};if !found{a.groups=append(a.groups,g)}}
 a.brands=uniqueWebWords(append(a.brands,b.brands...));a.models=uniqueWebWords(append(a.models,b.models...))
 if a.topic==""{a.topic=b.topic}else if b.topic!=""&&a.topic!=b.topic{a.topic="mixed"}
 return a
}
