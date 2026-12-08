package search

import(
 "errors"
 "sort"
 "strings"
 "unicode/utf8"
)
// Lexicon is immutable after construction. A curated local vocabulary
// extends the baseline; no user queries or external services are stored.
type Lexicon struct{
 known map[string]bool
 byLen [33][]string
 aliases map[string]string
}
const maxLexiconBytes=256<<10
const maxLexiconWords=4096
const maxLexiconAliases=1024
const defaultAliases="синоним:ноутбук\tлэптоп\nсиноним:смартфон\tмобильный телефон\nсиноним:автосервис\tремонт автомобилей\nсиноним:гостиница\tотель\nсиноним:электронная почта\temail\nсиноним:кондиционер\tсплит система\nсиноним:интернет магазин\tонлайн магазин\nсиноним:поисковая оптимизация\tseo\n"
func plainPhrase(s string)(string,bool){
 w,_,ok:=correctionWords(s);if !ok{return "",false};v:=strings.Join(w," ");return v,v==s
}
// ParseLexicon accepts one word per line or a directed synonym pair
// "синоним:source<TAB>target". Conflicts are rejected, not silently resolved.
// Up to 4096 words including baseline, 1024 directed alternatives.
func ParseLexicon(raw string)(*Lexicon,error){
 if len(raw)>maxLexiconBytes||!utf8.ValidString(raw){return nil,ErrQuery}
 l:=&Lexicon{known:map[string]bool{},aliases:map[string]string{}}
 add:=func(s string)bool{
  v,ok:=plainPhrase(s);if !ok||strings.Contains(v," "){return false}
  if l.known[v]{return true};if len(l.known)>=maxLexiconWords{return false}
  l.known[v]=true;n:=utf8.RuneCountInString(v);l.byLen[n]=append(l.byLen[n],v);return true
 }
 for _,w:=range starterWords{if !add(w){return nil,errors.New("invalid baseline vocabulary")}}
 for _,line:=range strings.Split(defaultAliases+raw,"\n"){
  line=strings.TrimSpace(line);if line==""||strings.HasPrefix(line,"#"){continue}
  if strings.HasPrefix(line,"синоним:"){
   a,b,ok:=strings.Cut(strings.TrimPrefix(line,"синоним:"),"\t")
   x,okX:=plainPhrase(a);y,okY:=plainPhrase(b)
   if !ok||!okX||!okY||x==y||len(l.aliases)>=maxLexiconAliases{return nil,errors.New("invalid synonym")}
   if prev,exists:=l.aliases[x];exists&&prev!=y{return nil,errors.New("ambiguous synonym")}
   l.aliases[x]=y
   for _,word:=range strings.Fields(x+" "+y){if utf8.RuneCountInString(word)>=3&&!add(word){return nil,errors.New("invalid synonym vocabulary")}}
   continue
  }
  if !add(line){return nil,errors.New("invalid vocabulary word")}
 }
 for i:=range l.byLen{sort.Strings(l.byLen[i])}
 return l,nil
}
var baselineLexicon=func()*Lexicon{l,e:=ParseLexicon("");if e!=nil{panic(e)};return l}()
func(l *Lexicon) typo(words []string)string{
 out:=append([]string(nil),words...);changed:=0
 for i,w:=range words{
  n:=utf8.RuneCountInString(w);if n<4||n>32||l.known[w]{continue}
  candidate:="";ambiguous:=false
  for length:=n-1;length<=n+1&&length<=32;length++{
   for _,v:=range l.byLen[length]{
    if !oneEdit(w,v){continue}
    if candidate!=""&&candidate!=v{ambiguous=true;break};candidate=v
   };if ambiguous{break}
  }
  if !ambiguous&&candidate!=""{out[i]=candidate;changed++}
 }
 if changed!=1{return ""};return strings.Join(out," ")
}
func(l *Lexicon) synonym(words []string)string{
 // Only a whole plain query or one unambiguous word replacement.
 if a:=l.aliases[strings.Join(words," ")];a!=""{return a}
 out:=append([]string(nil),words...);changed:=0
 for i,w:=range words{if a:=l.aliases[w];a!=""{out[i]=a;changed++}}
 if changed!=1{return ""};return strings.Join(out," ")
}
