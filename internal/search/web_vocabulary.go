package search

import (
 "context"
 "database/sql"
 "log"
 "sort"
 "strings"
 "sync/atomic"
 "time"
 "unicode/utf8"
)

const maxWebVocabulary=8192
const maxVocabularyTitles=5000
const maxVocabularyCandidates=30000

// Read-only corpus-derived lexicon, atomically replaced outside request paths.
// No user query or personal data is used as a vocabulary source.
type WebVocabulary struct{snapshot atomic.Pointer[Lexicon]}
func(e *Engine)SetWebVocabulary(v *WebVocabulary){e.webVocabulary=v}
func(v *WebVocabulary)Get(base *Lexicon)*Lexicon{if p:=v.snapshot.Load();p!=nil{return p};return base}
func(v *WebVocabulary)Run(ctx context.Context,db *sql.DB,base *Lexicon)error{
 ticker:=time.NewTicker(5*time.Minute);defer ticker.Stop()
 for{
  child,cancel:=context.WithTimeout(ctx,4*time.Second)
  counts,err:=loadVocabulary(child,db);cancel()
  if err==nil{v.snapshot.Store(extendVocabulary(base,counts))}else if ctx.Err()==nil{log.Printf("web vocabulary refresh failed: %v",err)}
  select{case <-ctx.Done():return nil;case <-ticker.C:}
 }
}
func loadVocabulary(ctx context.Context,db *sql.DB)(map[string]int,error){
 rows,e:=db.QueryContext(ctx,"SELECT title FROM corpus.web_vocabulary_titles()");if e!=nil{return nil,e};defer rows.Close()
 counts:=map[string]int{};n:=0
 for rows.Next(){var title string;if e=rows.Scan(&title);e!=nil{return nil,e};n++;if n>maxVocabularyTitles||len(title)>8192{return nil,ErrUnavailable}
  observeVocabulary(counts,title)
 }
 return counts,rows.Err()
}
func observeVocabulary(counts map[string]int,title string){
 words:=rankTokens(title);if len(words)>128{words=words[:128]}
 for _,w:=range uniqueWebWords(words){if _,ok:=plainPhrase(w);!ok{continue}
  if len(counts)>=maxVocabularyCandidates&&counts[w]==0{continue}
  counts[w]++
 }
}
func extendVocabulary(base *Lexicon,counts map[string]int)*Lexicon{
 if base==nil{base=baselineLexicon}
 l:=&Lexicon{known:map[string]bool{},aliases:map[string]string{}}
 for a,b:=range base.aliases{l.aliases[a]=b}
 add:=func(w string){if l.known[w]||len(l.known)>=maxWebVocabulary{return};n:=utf8.RuneCountInString(w);if n<3||n>32{return};l.known[w]=true;l.byLen[n]=append(l.byLen[n],w)}
 for w:=range base.known{add(w)}
 for _,w:=range brandAliases{add(w)}
 words:=make([]string,0,len(counts));for w,n:=range counts{if n>=2{words=append(words,w)}}
 sort.Slice(words,func(i,j int)bool{if counts[words[i]]!=counts[words[j]]{return counts[words[i]]>counts[words[j]]};return words[i]<words[j]})
 for _,w:=range words{add(w);if len(l.known)>=maxWebVocabulary{break}}
 for i:=range l.byLen{sort.Strings(l.byLen[i])}
 return l
}
// Bounded two-edit fallback for long Cyrillic words. An ambiguous nearest
// spelling is not silently selected. Models and Latin brands are untouched.
func(l *Lexicon)secondEdit(word string)string{
 n:=utf8.RuneCountInString(word);if n<6||n>20||l.known[word]{return ""}
 _,latin,ok:=correctionWords(word);if !ok||latin{return ""}
 x:=[]rune(word);candidate:="";tested:=0;comparisons:=0
 for k:=n-2;k<=n+2;k++{for _,w:=range l.byLen[k]{
  if tested>=4000{return ""};tested++
  if w==word||!strings.ContainsAny(w,"абвгдеёжзийклмнопрстуфхцчшщъыьэюя"){continue}
  y:=[]rune(w);if comparisons>=384{return ""};comparisons++
  if distanceAtMost2(x,y)>2{continue}
  if candidate!=""&&candidate!=w{return ""};candidate=w
 }}
 return candidate
}
func distanceAtMost2(a,b []rune)int{
 if len(a)>32||len(b)>32{return 3}
 var prev,curr [33]int;for j:=0;j<=len(b);j++{prev[j]=j}
 for i,x:=range a{
  curr[0]=i+1;best:=curr[0]
  for j,y:=range b{cost:=0;if x!=y{cost=1};v:=prev[j]+cost;if prev[j+1]+1<v{v=prev[j+1]+1};if curr[j]+1<v{v=curr[j]+1};curr[j+1]=v;if v<best{best=v}}
  if best>2{return 3};prev,curr=curr,prev
 }
 return prev[len(b)]
}
