package search

import "strings"

// Lexical identity and common inflections already accepted by the topic
// gate should count toward the presentation score as well. Exact coverage
// remains stronger than morphology; no inferred entity or model is added.
func presentationCoverage(wanted map[string]bool,words []string)float64{
 if len(wanted)==0{return 0}
 exact,identities,stems:=map[string]bool{},map[string]bool{},map[string]bool{}
 for _,w:=range words{exact[w]=true;identities[identityToken(w)]=true;stems[topicStem(w)]=true}
 score:=0.0
 for q:=range wanted{
  if exact[q]{score++;continue}
  if identities[identityToken(q)]||stems[topicStem(q)]{score+=.8;continue}
  if family:=objectFamily(q);family!=nil&&hasFamily(words,family){score+=.8}
 }
 return score/float64(len(wanted))
}

func geoTerm(w string)bool{
 return queryRegion(Plan{Branches:[][]Term{{{Text:w}}}})!=""
}
func hasNonGeoTerms(terms []string)bool{
 for _,w:=range terms{if !geoTerm(w){return true}}
 return false
}
func nonGeoPrimaryMatch(terms,words []string)bool{
 for _,q:=range terms{
  if geoTerm(q){continue}
  for _,w:=range words{if topicMatch(q,w){return true}}
 }
 return false
}

// One curated, unambiguous brand equivalent per plain query. Both
// alternatives retain every original term (including geography and model
// numbers). Never expand operators, constraints, or multi-brand queries.
var equivalentBrands=map[string]string{
 "avito":"авито","ozon":"озон","wildberries":"вайлдберриз","yandex":"яндекс","google":"гугл","vk":"вконтакте",
 "bmw":"бмв","mercedes":"мерседес","toyota":"тойота","hyundai":"хендай",
 "kia":"киа","audi":"ауди","volkswagen":"фольксваген","skoda":"шкода",
 "nissan":"ниссан","honda":"хонда","mazda":"мазда","iphone":"айфон",
 "samsung":"самсунг","xiaomi":"сяоми",
}
func equivalentBrandPlan(raw string,l *Lexicon)string{
 if !plainWeb(raw)||containsConstraint(raw){return ""}
 words:=rankTokens(raw);if len(words)<1||len(words)>8{return ""}
 if strings.Join(strings.Fields(strings.ToLower(raw))," ")!=strings.Join(words," "){return ""}
 at:=-1;canonical:=""
 for i,w:=range words{
  c:=w;if a:=brandAliases[w];a!=""{c=a};if a:=bmwTypo(w);a!=""{c=a}
  if equivalentBrands[c]==""{continue}
  if at!=-1{return ""};at=i;canonical=c
 }
 if at<0{return ""}
 latin:=append([]string(nil),words...);cyr:=append([]string(nil),words...)
 latin[at]=canonical;cyr[at]=equivalentBrands[canonical]
 // Preserve numeric and model identity. Cyrillic look-alike normalization
 // is already verified in the web token normalizer.
 for i,w:=range words{if i!=at{latin[i]=normalizeModel(w);cyr[i]=latin[i]}}
 a,b:=strings.Join(latin," "),strings.Join(cyr," ")
 if _,e:=Parse(a+" OR "+b);e!=nil{return ""}
 return a+" OR "+b
}
