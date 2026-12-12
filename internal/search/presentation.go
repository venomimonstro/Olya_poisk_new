package search

import (
 "context"
 "log"
 "regexp"
 "net/url"
 "database/sql"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

type Presentation struct{Title,Description,Headings,HeadingProfile,Snippet,Category,Region string; FirstObserved time.Time}
type PresentationSource interface{Load(context.Context,[]Revision)(map[Revision]Presentation,error)}
type PostgresPresentation struct{DB *sql.DB}

func(p PostgresPresentation)Load(ctx context.Context,refs []Revision)(map[Revision]Presentation,error){
 if p.DB==nil||len(refs)<1||len(refs)>100{return nil,ErrUnavailable}
 ids:=make([]int64,0,len(refs));wanted:=map[Revision]bool{}
 for _,r:=range refs{if r.DocumentID<=0||r.RevisionID<=0||wanted[r]{return nil,ErrUnavailable};wanted[r]=true;ids=append(ids,r.RevisionID)}
 query:="SELECT document_id,revision_id,title,description,headings,heading_profile,snippet,category,region,first_observed FROM corpus.search_context_fresh($1::bigint[])"
 // Avoid per-origin corpus scans on the request path. Page-level geography
 // remains available; site-level enrichment belongs outside live search.
 rows,e:=p.DB.QueryContext(ctx,query,ids);if e!=nil{return nil,e};defer rows.Close()
 out:=map[Revision]Presentation{}
 for rows.Next(){var r Revision;var v Presentation;if e=rows.Scan(&r.DocumentID,&r.RevisionID,&v.Title,&v.Description,&v.Headings,&v.HeadingProfile,&v.Snippet,&v.Category,&v.Region,&v.FirstObserved);e!=nil{return nil,e};if !wanted[r]||len(v.Title)>8192||len(v.Description)>8192||len(v.Headings)>8192||len(v.HeadingProfile)>51||len(v.Snippet)>2048||len(v.Category)>64||len(v.Region)>64{return nil,ErrUnavailable};out[r]=v}
 return out,rows.Err()
}
func(e *Engine)SetPresentationSource(s PresentationSource){e.presentation=s}
func presentationScore(s string,p Plan)float64{
 best:=0.0;tokens:=rankTokens(s)
 for _,b:=range p.Branches{wanted:=map[string]bool{};var phrase []string;for _,t:=range b{w:=strings.Fields(t.Text);phrase=append(phrase,w...);for _,v:=range w{wanted[v]=true}};v:=presentationCoverage(wanted,tokens);if containsSequence(tokens,phrase){v+=.2};if v>best{best=v}}
 return best
}
func usefulText(s string,min,max int)bool{
 if !utf8.ValidString(s)||strings.Contains(s,"{{")||strings.Contains(s,"}}"){return false}
 n,letters:=0,0;for _,r:=range s{n++;if unicode.IsLetter(r)||unicode.IsDigit(r){letters++}}
 return n>=min&&n<=max&&letters*2>=n
}
func choosePresentation(h Hit,v Presentation,p Plan)Hit{
 title:=strings.Join(strings.Fields(v.Title)," ")
 if !usefulText(title,3,200)||document.KeywordListTitle(title){title=""}
 if title==""&&usefulText(h.Title,3,200)&&!document.KeywordListTitle(h.Title){title=h.Title}
 best:=presentationScore(title,p)
 // Old revisions flattened headings. Only use them as a single heading if
 // the observed heading profile confirms exactly one heading.
 hp,_:=document.ParseHeadingProfile(v.HeadingProfile)
 count:=0;for _,n:=range hp.Counts{count+=n}
 if count==1||strings.Contains(v.Headings," | "){
  for _,raw:=range strings.Split(v.Headings," | "){candidate:=strings.Join(strings.Fields(raw)," ");if !usefulText(candidate,3,180)||navigationNoise(candidate){continue};score:=presentationScore(candidate,p);if score>best||title==""{title,best=candidate,score}}
 }
 if title!=""{h.Title=title}else{h.Title=h.Host}
 desc:=strings.Join(strings.Fields(v.Description)," ")
 snippet:=strings.Join(strings.Fields(v.Snippet)," ")
 if usefulText(desc,30,600)&&!navigationNoise(desc)&&(presentationScore(desc,p)>=presentationScore(snippet,p)||navigationNoise(snippet)){snippet=desc}
 if navigationNoise(snippet)||document.KeywordListTitle(snippet)||strings.Contains(snippet,"{{")||strings.Contains(snippet,"}}"){snippet=""}
 if len(snippet)<=2048{h.Snippet=snippet}
 return h
}
// Detect dense legacy navigation lists, without treating any single menu word
// as evidence. Actual sentences about these topics remain eligible.
var navTerms=regexp.MustCompile("(?i)(^|[^\\pL])(?:новости|статьи|каталог|контакты|подписка|инвестиции|мероприятия|недвижимость|телеканал|газета|политика|экономика|финансы|исследования|тест-драйвы|компании|бизнес|главная|рубрики|навигация|практика|гаджеты|тюнинг|интервью|обзоры|комплектации|реклама)([^\\pL]|$)")
func navigationNoise(s string)bool{
 if len([]rune(s))<60{return false}
 // Replace punctuation with spaces and count individual words, independently
 // of shared separators between adjacent matches.
 words:=rankTokens(s);n:=0
 for _,w:=range words{if navTerms.MatchString(w){n++}}
 // A flat legacy list can be longer than a modern description. Detect
 // multiple independent menu signals even when the list is very long.
 return n>=5&&(n*6>=len(words)||n>=8&&strings.Count(s,".")+strings.Count(s,"!")+strings.Count(s,"?")<=1)
}
func(e *Engine)rerankPresentation(ctx context.Context,p Plan,candidates []scored)[]scored{
 if len(candidates)==0{return candidates}
 weights:=DefaultTuning();if e.tuning!=nil{weights=e.tuning.Get()}
 // Bounded one-batch read for the highest ranked candidates before pagination.
 sortScores(candidates)
 if len(candidates)>100{candidates=candidates[:100]}
 refs:=make([]Revision,0,len(candidates))
 for _,v:=range candidates{refs=append(refs,Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID})}
 child,cancel:=context.WithTimeout(ctx,100*time.Millisecond);defer cancel()
 if region:=queryRegion(p);region!=""{child=WithRegion(child,region)}
 data,err:=e.presentation.Load(child,refs)
 if err!=nil||child.Err()!=nil{
  log.Printf("search presentation unavailable: %v",err)
  out:=candidates[:0]
  for _,v:=range candidates{if navigationNoise(v.hit.Snippet)||strings.Contains(v.hit.Snippet,"{{"){v.hit.Snippet=""};title:=presentationScore(v.hit.Title,p);snippet:=presentationScore(v.hit.Snippet,p);path:=0.0;if u,e:=url.Parse(v.hit.URL);e==nil{path=presentationScore(u.Path,p)};if !objectEvidence(ctx,p,v.hit,Presentation{})||!topicalEvidence(p,v.hit,Presentation{})||!navigationEvidence(ctx,v.hit,Presentation{}){continue};if strictBrandQuery(p)&&title==0&&snippet==0&&path==0{continue};v.score*=1+weights.Title*title+weights.URL*path+weights.Snippet*snippet+weights.Intent*purchaseEvidence(p,v.hit)*commercialWeight(ctx);v.score*=coherentWeight(ctx,p,v.hit,Presentation{})*navigationWeight(ctx,v.hit)*informationWeight(ctx,v.hit)*intentEvidence(ctx,v.hit,Presentation{})*originalCoverageWeight(ctx,v.hit,Presentation{});out=append(out,v)}
  sortScores(out);return out
 }
 out:=candidates[:0]
 for i,v:=range candidates{
  meta,ok:=data[refs[i]];if !ok{continue}
  if document.SafetyReason(meta.Title,meta.Headings,meta.Description+" "+meta.Snippet).Rejected()||document.KeywordListTitle(meta.Title){continue}
  if !objectEvidence(ctx,p,v.hit,meta)||!topicalEvidence(p,v.hit,meta)||!navigationEvidence(ctx,v.hit,meta){continue}
  v.score*=coherentWeight(ctx,p,v.hit,meta)
  v.hit=choosePresentation(v.hit,meta,p)
  // Prefer evidence in actual title, heading, or meaningful description.
  // Body-only matches are retained, but do not outrank topical results.
  topical:=presentationScore(v.hit.Title,p)
  supporting:=presentationScore(v.hit.Snippet,p)
  urlScore:=0.0;if u,err:=url.Parse(v.hit.URL);err==nil{urlScore=presentationScore(u.Path,p)}
  v.score*=1+weights.Title*topical+weights.URL*urlScore+weights.Snippet*supporting+weights.Intent*purchaseEvidence(p,v.hit)*commercialWeight(ctx)
  v.score*=navigationWeight(ctx,v.hit)*freshnessMultiplier(meta.FirstObserved,time.Now())*contextMultiplier(p,meta)*regionalBoost(ctx,p,meta)*informationWeight(ctx,v.hit)*intentEvidence(ctx,v.hit,meta)*originalCoverageWeight(ctx,v.hit,meta)
  // A strong topical match belongs ahead of general portal pages. The
  // original title is never rewritten to contain an invented query.
  if topical==0&&urlScore==0&&supporting==0{v.score*=.2}
  if strictBrandQuery(p)&&topical==0&&urlScore==0&&supporting==0{continue}
  out=append(out,v)
 }
 sortScores(out)
 return out
}

// Single Latin words such as BMW should not return pages with no visible
// evidence whatsoever. Russian morphology, phrases and operators retain
// ordinary lexical fallback.
func strictBrandQuery(p Plan)bool{
 if p.Site!=""||len(p.Excluded)>0{return false}
 if len(p.Branches)==2&&len(p.Branches[0])==1&&len(p.Branches[1])==1&&p.Branches[0][0].Text=="bmw"&&p.Branches[1][0].Text=="бмв"{return true}
 if len(p.Branches)!=1||len(p.Branches[0])!=1{return false}
 w:=p.Branches[0][0].Text;if len(w)<2||len(w)>20{return false}
 switch w{case "bmw","mercedes","toyota","volkswagen","hyundai","kia","audi","ford","nissan","honda","mazda","skoda","renault","peugeot","subaru","volvo","porsche","lexus","chery","geely","haval":return true}
 return false
}
func queryRegion(p Plan)string{
 // Only an explicit geographic word in the query is a location signal.
 // Unknown/multiregional pages remain eligible; no inferred user location.
 region:=""
 for _,branch:=range p.Branches{var phrase []string;for _,term:=range branch{phrase=append(phrase,strings.Fields(term.Text)...)};joined:=" "+strings.Join(phrase," ")+" ";if strings.Contains(joined," нижний новгород ")||strings.Contains(joined," нижнем новгороде "){if region!=""&&region!="Нижний Новгород"{return ""};region="Нижний Новгород"};for _,term:=range branch{for _,word:=range strings.Fields(term.Text){
  next:="";switch word{
  case "москва","москве","московский","московская","москвы","moscow":next="Москва"
  case "петербург","петербурге","спб","петербурга":next="Санкт-Петербург"
  case "казань","казани":next="Казань"
  case "екатеринбург","екатеринбурге":next="Екатеринбург"
  case "новосибирск","новосибирске":next="Новосибирск"
  case "краснодар","краснодаре":next="Краснодар"
  case "самара","самаре":next="Самара"
  case "ростов","ростове","ростова":next="Ростов-на-Дону"
  case "волгоград","волгограде","волгограда":next="Волгоград"
  case "уфа","уфе","уфы":next="Уфа"
  case "пермь","перми":next="Пермь"
  case "челябинск","челябинске","челябинска":next="Челябинск"
  case "воронеж","воронеже","воронежа":next="Воронеж"
  }
  if next!=""{if region!=""&&region!=next{return ""};region=next}
 }}}
 return region
}
func contextMultiplier(p Plan,v Presentation)float64{
 region:=queryRegion(p)
 factor:=1.0
 if region!=""&&v.Region==region{factor*=1.35}
 if len(p.Branches)==1{for _,term:=range p.Branches[0]{for _,word:=range strings.Fields(term.Text){
  category:="";switch word{case "bmw","mercedes","toyota","авто","автомобиль","автосервис","автозапчасти":category="Авто и мото";case "квартира","ипотека","недвижимость":category="Недвижимость";case "стоматология","клиника","врач":category="Здоровье";case "репетитор","университет","обучение":category="Образование";case "маникюр","косметолог":category="Красота";case "ресторан","кафе","рецепт":category="Еда и рестораны"}
  if category!=""&&category==v.Category{return factor*1.15}
 }}}
 return factor
}

// Diversity is applied within topical and supporting tiers separately.
// A portal mentioning a brand in its description must not displace a
// dedicated model page merely because it comes from a different host.
func selectTopicalBrand(candidates []scored,p Plan,limit int)[]Hit{
 top:=make([]scored,0,len(candidates));weak:=make([]scored,0,len(candidates))
 for _,v:=range candidates{
  path:=0.0;if u,e:=url.Parse(v.hit.URL);e==nil{path=presentationScore(u.Path,p)}
  if presentationScore(v.hit.Title,p)>0||path>0{top=append(top,v)}else{weak=append(weak,v)}
 }
 out:=selectCandidates(top,p.Site,limit)
 if len(out)==limit{return out}
 seen:=map[int64]bool{};for _,v:=range out{seen[v.DocumentID]=true}
 for _,v:=range selectCandidates(weak,p.Site,limit){if !seen[v.DocumentID]{out=append(out,v)};if len(out)==limit{break}}
 return out
}
