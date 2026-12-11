package search

import (
 "context"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "database/sql"
 "strings"
 "time"
)

// ProductCard uses an authorized published page. Prices and availability are
// optional merchant feed observations, never synthesized from snippets.
type ProductCard struct {
 Hit
 Price, Currency, Availability string
 Updated string
 Picture string
}
type ProductSource interface{Find(context.Context,string,string,int)([]ProductCard,error)}
type PostgresProducts struct{DB *sql.DB; Policy Policy; Vocabulary *WebVocabulary}
func(p PostgresProducts) Find(ctx context.Context,raw,region string,limit int)([]ProductCard,error){
 if p.DB==nil||p.Policy==nil||limit<1||limit>100||!ValidRegion(region){return nil,ErrUnavailable}
 var lex *Lexicon;if p.Vocabulary!=nil{lex=p.Vocabulary.Get(nil)};q:=productQueryWithLexicon(raw,lex);if q==""||len(q)>1024{return nil,nil}
 if plan,e:=ParseWeb(raw);e==nil{if explicit:=queryRegion(plan);explicit!=""{region=explicit}}
 child,cancel:=context.WithTimeout(ctx,180*time.Millisecond);defer cancel()
 rows,e:=p.DB.QueryContext(child,"SELECT document_id,revision_id,origin_id,host,url,title,snippet,price,currency,availability,updated,picture FROM corpus.find_products_with_images($1,$2,$3)",q,region,limit)
 if e!=nil{return nil,e};defer rows.Close()
 var cards []ProductCard;var refs []Revision;seen:=map[int64]bool{}
 for rows.Next(){var v ProductCard
  if e=rows.Scan(&v.DocumentID,&v.RevisionID,&v.SiteID,&v.Host,&v.URL,&v.Title,&v.Snippet,&v.Price,&v.Currency,&v.Availability,&v.Updated,&v.Picture);e!=nil{return nil,e}
  if !safeHit(v.Hit)||v.DocumentID<=0||v.RevisionID<=0||v.SiteID<=0||seen[v.DocumentID]||len(v.Price)>32||len(v.Currency)>8||len(v.Updated)>32||len(cards)>=limit{return nil,ErrUnavailable}
  // Keep exact model and SKU tokens even when the language stemmer relaxes text.
  wanted:=rankTokens(q);title:=rankTokens(v.Title+" "+v.URL);ok:=true
  for _,w:=range wanted{hasDigit:=false;for _,r:=range w{if r>='0'&&r<='9'{hasDigit=true;break}};if !hasDigit{continue};found:=false;for _,t:=range title{if t==w{found=true;break}};if !found{ok=false;break}}
  if !ok{continue}
  plan,err:=Parse(q);if err!=nil||!topicalEvidence(plan,v.Hit,Presentation{}){continue}
  if document.SafetyReason(v.Title,"",v.Snippet).Rejected(){continue}
  v.Picture=document.ImageURL(v.Picture,v.URL)
  v.Price=strings.TrimSuffix(v.Price,".00")
  cards=append(cards,v);seen[v.DocumentID]=true;refs=append(refs,Revision{DocumentID:v.DocumentID,RevisionID:v.RevisionID})
 }
 if e=rows.Err();e!=nil{return nil,e}
 allowed,e:=p.Policy.Check(refs);if e!=nil||len(allowed)!=len(refs)||child.Err()!=nil{return nil,ErrUnavailable}
 out:=cards[:0];for i,v:=range cards{if allowed[i]{out=append(out,v)}}
 return out,nil
}
