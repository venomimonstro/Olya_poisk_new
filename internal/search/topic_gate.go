package search

import (
 "net/url"
 "strings"
)

// A conservative lexical gate independent of site category and rank.
// Common Russian inflections are normalized without guessing identities.
func topicStem(w string)string{
 w=strings.ReplaceAll(w,"ё","е")
 if strings.IndexFunc(w,func(r rune)bool{return r<'а'||r>'я'})>=0{return w}
 for _,s:=range []string{"иями","ями","ами","ого","ему","ому","ыми","ими","иях","ией","ий","ый","ой","ая","яя","ое","ее","ую","юю","ов","ев","ей","ам","ям","ах","ях","ом","ем","ию","ия","ии","а","я","ы","и","у","ю","е","о","ь"}{
  if strings.HasSuffix(w,s){v:=strings.TrimSuffix(w,s);if len([]rune(v))>=4{return v}}
 }
 return w
}
func topicMatch(a,b string)bool{
 if identityToken(a)==identityToken(b){return true}
 if f:=objectFamily(a);f!=nil&&hasFamily([]string{b},f){return true}
 return topicStem(a)==topicStem(b)
}
func topicalTerms(p Plan)[][]string{
 var out [][]string
 for _,branch:=range p.Branches{
  var terms []string
  for _,t:=range branch{for _,w:=range rankTokens(t.Text){
   if !t.Exact&&!t.Phrase&&(queryNoise[w]||intentWord(w)){continue}
   switch w{case "такое","такой","официальный","официальная","сайт","вход","рядом","сколько","когда","зачем","выбрать","выбор","недорого","дешево","дёшево","работает","делать":if !t.Exact&&!t.Phrase{continue}}
   terms=append(terms,w)
  }}
  if len(terms)==0{for _,t:=range branch{terms=append(terms,rankTokens(t.Text)...)}}
  out=append(out,uniqueWebWords(terms))
 }
 return out
}
func topicalEvidence(p Plan,h Hit,m Presentation)bool{
 path:="";if u,e:=url.Parse(h.URL);e==nil{path=u.Path}
 primary:=rankTokens(h.Title+" "+m.Title+" "+path+" "+hostIdentity(h.Host))
 // Only individual substantive headings can provide independent evidence.
 // Do not join unrelated menu items into a synthetic matching heading.
 var headings [][]string
 for _,s:=range strings.Split(m.Headings," | "){
  if !usefulText(s,3,180)||navigationNoise(s){continue}
  words:=rankTokens(s)
  if len(words)>=2{headings=append(headings,words)}
 }
 var secondary []string
 for _,words:=range headings{secondary=append(secondary,words...)}
 neutral:=neutralTopicTitle(h.Title)&&(m.Title==""||neutralTopicTitle(m.Title))
 var supporting []string
 for _,s:=range []string{h.Snippet,m.Snippet,m.Description}{if !navigationNoise(s)&&!strings.Contains(s,"{{"){supporting=append(supporting,rankTokens(s)...)}}
 matches:=func(w string,words []string)bool{for _,v:=range words{if topicMatch(w,v){return true}};return false}
 for _,terms:=range topicalTerms(p){
  n,total:=0,0
  for _,w:=range terms{
   a,b:=matches(w,primary),matches(w,secondary)
   if a{n++}
   if a||b||matches(w,supporting){total++}
  }
  if len(terms)==0{continue}
  // Require all substantive terms, including numbers. Never fill a SERP
  // with candidates matching only a city or a transaction verb.
  if total!=len(terms){continue}
  if n>0{
   // A city or region in the title is not a substitute for the requested
   // subject. Apply only when there is a non-geographic substantive term.
   if !hasNonGeoTerms(terms)||nonGeoPrimaryMatch(terms,primary){return true}
  }
  if neutral||len(terms)>=2{
   for _,words:=range headings{
    all:=true
    for _,w:=range terms{if !matches(w,words){all=false;break}}
    if all{return true}
   }
  }
 }
 return false
}
func filterTopical(ctxPlan Plan,in []scored)[]scored{
 out:=in[:0];for _,v:=range in{if topicalEvidence(ctxPlan,v.hit,Presentation{}){out=append(out,v)}};return out
}

// A generic page title is not a contradictory topic. A substantive heading
// can identify an otherwise generically named landing page. Keep this list
// narrow: arbitrary domain names and automotive/news titles are not neutral.
func neutralTopicTitle(s string)bool{
 switch strings.Join(rankTokens(s)," "){
 case "","предложения","актуальные предложения","каталог","главная","главная страница","список","результаты","товары","услуги","offers","catalog","home","products","services":return true
 }
 return false
}
