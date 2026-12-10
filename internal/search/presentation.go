package search

import (
 "context"
 "log"
 "regexp"
 "database/sql"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

type Presentation struct{Title,Description,Headings,HeadingProfile,Snippet string}
type PresentationSource interface{Load(context.Context,[]Revision)(map[Revision]Presentation,error)}
type PostgresPresentation struct{DB *sql.DB}

func(p PostgresPresentation)Load(ctx context.Context,refs []Revision)(map[Revision]Presentation,error){
 if p.DB==nil||len(refs)<1||len(refs)>100{return nil,ErrUnavailable}
 ids:=make([]int64,0,len(refs));wanted:=map[Revision]bool{}
 for _,r:=range refs{if r.DocumentID<=0||r.RevisionID<=0||wanted[r]{return nil,ErrUnavailable};wanted[r]=true;ids=append(ids,r.RevisionID)}
 rows,e:=p.DB.QueryContext(ctx,"SELECT document_id,revision_id,title,description,headings,heading_profile,snippet FROM corpus.search_presentation($1::bigint[])",ids);if e!=nil{return nil,e};defer rows.Close()
 out:=map[Revision]Presentation{}
 for rows.Next(){var r Revision;var v Presentation;if e=rows.Scan(&r.DocumentID,&r.RevisionID,&v.Title,&v.Description,&v.Headings,&v.HeadingProfile,&v.Snippet);e!=nil{return nil,e};if !wanted[r]||len(v.Title)>8192||len(v.Description)>8192||len(v.Headings)>8192||len(v.HeadingProfile)>51||len(v.Snippet)>2048{return nil,ErrUnavailable};out[r]=v}
 return out,rows.Err()
}
func(e *Engine)SetPresentationSource(s PresentationSource){e.presentation=s}
func presentationScore(s string,p Plan)float64{
 best:=0.0;tokens:=rankTokens(s)
 for _,b:=range p.Branches{wanted:=map[string]bool{};var phrase []string;for _,t:=range b{w:=strings.Fields(t.Text);phrase=append(phrase,w...);for _,v:=range w{wanted[v]=true}};v:=coverage(wanted,tokens);if containsSequence(tokens,phrase){v+=.2};if v>best{best=v}}
 return best
}
func usefulText(s string,min,max int)bool{
 if !utf8.ValidString(s)||strings.Contains(s,"{{")||strings.Contains(s,"}}"){return false}
 n,letters:=0,0;for _,r:=range s{n++;if unicode.IsLetter(r)||unicode.IsDigit(r){letters++}}
 return n>=min&&n<=max&&letters*2>=n
}
func choosePresentation(h Hit,v Presentation,p Plan)Hit{
 title:=strings.Join(strings.Fields(v.Title)," ")
 if !usefulText(title,3,200){title=h.Title}
 best:=presentationScore(title,p)
 // Old revisions flattened headings. Only use them as a single heading if
 // the observed heading profile confirms exactly one heading.
 hp,_:=document.ParseHeadingProfile(v.HeadingProfile)
 count:=0;for _,n:=range hp.Counts{count+=n}
 if count==1||strings.Contains(v.Headings," | "){
  for _,raw:=range strings.Split(v.Headings," | "){candidate:=strings.Join(strings.Fields(raw)," ");if !usefulText(candidate,3,180){continue};score:=presentationScore(candidate,p);if score>best||title==""{title,best=candidate,score}}
 }
 if title!=""{h.Title=title}
 desc:=strings.Join(strings.Fields(v.Description)," ")
 snippet:=strings.Join(strings.Fields(v.Snippet)," ")
 if usefulText(desc,30,600)&&!navigationNoise(desc){snippet=desc}
 if navigationNoise(snippet){snippet=""}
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
 return n>=5&&n*5>=len(words)
}
func(e *Engine)rerankPresentation(ctx context.Context,p Plan,candidates []scored)[]scored{
 if len(candidates)==0{return candidates}
 // Bounded one-batch read for the highest ranked candidates before pagination.
 sortScores(candidates)
 if len(candidates)>100{candidates=candidates[:100]}
 refs:=make([]Revision,0,len(candidates))
 for _,v:=range candidates{refs=append(refs,Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID})}
 child,cancel:=context.WithTimeout(ctx,100*time.Millisecond);defer cancel()
 data,err:=e.presentation.Load(child,refs)
 if err!=nil||child.Err()!=nil{
  log.Printf("search presentation unavailable: %v",err)
  for i:=range candidates{if navigationNoise(candidates[i].hit.Snippet){candidates[i].hit.Snippet=""}}
  return candidates
 }
 out:=candidates[:0]
 for i,v:=range candidates{
  meta,ok:=data[refs[i]];if !ok{continue}
  v.hit=choosePresentation(v.hit,meta,p)
  // Prefer evidence in actual title, heading, or meaningful description.
  // Body-only matches are retained, but do not outrank topical results.
  topical:=presentationScore(v.hit.Title,p)
  supporting:=presentationScore(v.hit.Snippet,p)
  v.score*=1+2.5*topical+.35*supporting
  out=append(out,v)
 }
 sortScores(out)
 return out
}
