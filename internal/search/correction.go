package search

import (
 "context"
 "strings"
 "time"
 "unicode/utf8"
)

// SearchDetailed retains exact results and offers a verified alternative.
// SearchPage may instead return verified results for a recovered natural-language
// query, marking the actual formulation in Suggestion.
type SearchResult struct {
 Hits []Hit `json:"hits"`
 Suggestion string `json:"suggestion,omitempty"`
}

// SearchDetailed shares the ordinary search concurrency gate on every probe.
// A single overall deadline bounds the original search and up to two optional
// probes. The scoped and existing API methods retain exact-query semantics.
func(e *Engine) SearchDetailed(ctx context.Context, raw string)(SearchResult,error){
 return searchWithLexicon(ctx,raw,e.Search,e.lexicon)
}

func searchWithSuggestion(ctx context.Context,raw string,run func(context.Context,string)([]Hit,error))(SearchResult,error){
 return searchWithLexicon(ctx,raw,run,nil)
}
func searchWithLexicon(ctx context.Context,raw string,run func(context.Context,string)([]Hit,error),lex *Lexicon)(SearchResult,error){
 ctx,cancel:=context.WithTimeout(ctx,500*time.Millisecond);defer cancel()
 hits,err:=run(ctx,raw);if err!=nil{return SearchResult{},err}
 out:=SearchResult{Hits:hits}
 if len(hits)!=0{return out,nil}
 for _,candidate:=range lex.corrections(raw){
  deadline,_:=ctx.Deadline();if time.Until(deadline)<150*time.Millisecond{break}
  // Optional probes may fail or be refused under load. Do not retry or
  // advertise an unverified suggestion; the original empty result is valid.
  found,e:=run(ctx,candidate);if e!=nil||ctx.Err()!=nil{break}
  if len(found)>0{out.Suggestion=candidate;break}
 }
 return out,nil
}

// Only plain short single-script queries are eligible. Operators, quoted
// phrases, model numbers, URLs and punctuation remain exactly as typed.
func correctionWords(raw string)([]string,bool,bool){
 if len(raw)>256||!utf8.ValidString(raw){return nil,false,false}
 words:=strings.Fields(raw);if len(words)<1||len(words)>4{return nil,false,false}
 latin,cyr:=false,false
 for i,w:=range words{
  if w=="OR"||utf8.RuneCountInString(w)>32{return nil,false,false}
  w=strings.ToLower(w);words[i]=w
  for _,r:=range w{
   switch{case r>='a'&&r<='z':latin=true;case r>='а'&&r<='я'||r=='ё':cyr=true;default:return nil,false,false}
  }
 }
 if latin==cyr{return nil,false,false}
 if len(words)==1&&utf8.RuneCountInString(words[0])<3{return nil,false,false}
 return words,latin,true
}

const enKeys="qwertyuiop[]asdfghjkl;'zxcvbnm,.`"
const ruKeys="йцукенгшщзхъфывапролджэячсмитьбюё"
func layoutWords(words []string,latin bool)string{
 from,to:=[]rune(enKeys),[]rune(ruKeys);if !latin{from,to=to,from}
 var b strings.Builder
 for i,w:=range words{if i>0{b.WriteByte(' ')};for _,r:=range w{
  pos:=-1;for j,k:=range from{if k==r{pos=j;break}}
  if pos<0{return ""};v:=to[pos]
  if !latin&&(v<'a'||v>'z'){return ""};b.WriteRune(v)
 }};return b.String()
}

type translitPair struct{from,to string}
// Greedy, deterministic Russian transliteration. This is intentionally a
// small reversible-ish heuristic, not language detection or a dictionary.
var translit=[]translitPair{
 {"shch","щ"},{"sch","щ"},{"yo","ё"},{"zh","ж"},{"kh","х"},{"ts","ц"},{"ch","ч"},{"sh","ш"},{"yu","ю"},{"ya","я"},{"ye","е"},
 {"a","а"},{"b","б"},{"c","к"},{"d","д"},{"e","е"},{"f","ф"},{"g","г"},{"h","х"},{"i","и"},{"j","й"},{"k","к"},{"l","л"},{"m","м"},{"n","н"},{"o","о"},{"p","п"},{"r","р"},{"s","с"},{"t","т"},{"u","у"},{"v","в"},{"w","в"},{"x","кс"},{"y","ы"},{"z","з"},
}
func transliterate(words []string)string{
 var b strings.Builder
 for i,w:=range words{if i>0{b.WriteByte(' ')};for len(w)>0{
  matched:=false;for _,p:=range translit{if strings.HasPrefix(w,p.from){b.WriteString(p.to);w=w[len(p.from):];matched=true;break}}
  if !matched{return ""}
 }};return b.String()
}

// Small built-in vocabulary for conservative one-edit correction. No claim
// of general Russian spelling coverage; do not correct known words or ties.
const starterVocabulary="автомобиль адрес аптека билет билеты бухгалтерия вакансии врач доставка документы заказать заказ изготовление интернет карта каталог купить лечение магазин маркетинг мебель москва новости обучение одежда оплата отзывы поиск погода покупка продажа работа разработка ремонт ресторан россия сайт сантехника сервис скидки стоимость строительство товары товар телефон телефона телефоны техника услуги услуга установка цена цены электроника юридический язык английский привет компьютер ноутбук ноутбука ноутбуки смартфон гостиница отель расписание поезд поездка такси продукты рецепт консультация оборудование доставка настройка продвижение квартира квартиры квартиру аренда недвижимость обучение школа университет онлайн бесплатно"
var starterWords=strings.Fields(starterVocabulary)
func oneEdit(a,b string)bool{
 x,y:=[]rune(a),[]rune(b);if len(x)>len(y){x,y=y,x};if len(y)-len(x)>1{return false}
 i:=0;for i<len(x)&&x[i]==y[i]{i++}
 if len(x)==len(y){
  if i==len(x){return false}
  if string(x[i+1:])==string(y[i+1:]){return true}
  return i+1<len(x)&&x[i]==y[i+1]&&x[i+1]==y[i]&&string(x[i+2:])==string(y[i+2:])
 }
 return string(x[i:])==string(y[i+1:])
}
func corrections(raw string)[]string{return baselineLexicon.corrections(raw)}
func(l *Lexicon) corrections(raw string)[]string{
 if l==nil{l=baselineLexicon}
 words,latin,ok:=correctionWords(raw);if !ok{return nil}
 original:=strings.Join(words," ");out:=make([]string,0,2)
 add:=func(v string){if len(out)>=2||v==""||v==original{return};for _,x:=range out{if x==v{return}};if _,e:=Parse(v);e==nil{out=append(out,v)}}
 if latin{add(l.synonym(words));add(l.typo(words));add(layoutWords(words,true));add(transliterate(words))}else{add(l.typo(words));add(l.synonym(words));add(layoutWords(words,false))}
 return out
}
