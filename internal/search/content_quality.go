package search

import (
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "math"
 "sort"
 "strings"
 "time"
)

// QualitySignal contains only versioned metadata of an eligible published
// revision. No text, query history or personal identifiers are fetched.
type QualitySignal struct {
 OriginID int64 `json:"origin_id"`
 Flags int `json:"flags"`
 Tokens int `json:"tokens"`
 BodyHash string `json:"body_hash"`
 Product bool `json:"product"`
 ProductKey string `json:"product_key"`
}
const (
 flagRepetitive=2
 flagSparseLetters=16
)
func validDigest(s string)bool{
 b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&hex.EncodeToString(b)==s
}
func(s QualitySignal) Valid()bool{
 return s.OriginID>0&&s.Flags>=0&&s.Flags<=31&&s.Tokens>=0&&s.Tokens<=131072&&validDigest(s.BodyHash)&&
 (s.ProductKey==""||s.Product&&strings.HasPrefix(s.ProductKey,"product:")&&validDigest(strings.TrimPrefix(s.ProductKey,"product:")))
}
// QualitySource is an optional, read-only signal adapter. It is never
// a publication authority. Missing or unavailable signals remain neutral.
type QualitySource interface{LoadQuality(context.Context,[]Revision)(map[Revision]QualitySignal,error)}
type PostgresQuality struct{DB *sql.DB}
func(p PostgresQuality) LoadQuality(ctx context.Context,refs []Revision)(map[Revision]QualitySignal,error){
 if p.DB==nil||len(refs)>300{return nil,errors.New("invalid quality request")}
 out:=make(map[Revision]QualitySignal,len(refs));if len(refs)==0{return out,nil}
 ids:=make([]int64,0,len(refs));requested:=make(map[Revision]bool,len(refs))
 for _,r:=range refs{if r.DocumentID<=0||r.RevisionID<=0||requested[r]{return nil,errors.New("invalid quality reference")};requested[r]=true;ids=append(ids,r.RevisionID)}
 rows,e:=p.DB.QueryContext(ctx,`SELECT document_id,revision_id,origin_id,quality_flags,token_count,body_hash,is_product,product_key FROM corpus.search_quality($1::bigint[])`,ids)
 if e!=nil{return nil,e};defer rows.Close()
 for rows.Next(){
  var r Revision;var s QualitySignal
  if e=rows.Scan(&r.DocumentID,&r.RevisionID,&s.OriginID,&s.Flags,&s.Tokens,&s.BodyHash,&s.Product,&s.ProductKey);e!=nil{return nil,e}
  if !requested[r]||!s.Valid(){return nil,errors.New("unexpected quality signal")}
  if _,ok:=out[r];ok{return nil,errors.New("duplicate quality signal")};out[r]=s
 }
 return out,rows.Err()
}
func contentMultiplier(s QualitySignal)float64{
 // Do not punish short pages, missing headings or non-Latin scripts.
 // Numeric/product catalogs may be legitimately sparse; sparse alone is neutral.
 if s.Tokens>=100&&s.Flags&flagRepetitive!=0{
  if s.Flags&flagSparseLetters!=0&&!s.Product{return .76}
  return .88
 }
 return 1
}
type duplicateKey struct{origin int64;hash,product string}
func keyFor(s QualitySignal)(duplicateKey,bool){
 if !s.Valid()||s.Tokens<30||s.Product&&s.ProductKey==""{return duplicateKey{},false}
 return duplicateKey{s.OriginID,s.BodyHash,s.ProductKey},true
}
func sortScores(c []scored){
 sort.Slice(c,func(i,j int)bool{a,b:=c[i],c[j];if a.score==b.score{if a.hit.DocumentID==b.hit.DocumentID{return a.hit.RevisionID>b.hit.RevisionID};return a.hit.DocumentID<b.hit.DocumentID};return a.score>b.score})
}
// rerankContent performs a bounded deterministic adjustment of already
// policy-filtered candidates. It never bans or merges a document. The best
// scoring same-origin exact-body candidate is preferred; no cross-origin
// ownership or original authorship is inferred.
func rerankContent(c []scored,signals map[Revision]QualitySignal){
 for i:=range c{
  h:=c[i].hit;s,ok:=signals[Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID}]
  if ok&&s.Valid()&&s.OriginID==h.SiteID{c[i].score*=contentMultiplier(s)}
 }
 sortScores(c)
 seen:=map[duplicateKey]bool{}
 for i:=range c{
  h:=c[i].hit;s,ok:=signals[Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID}]
  if !ok||s.OriginID!=h.SiteID{continue};k,ok:=keyFor(s);if !ok{continue}
  if seen[k]{c[i].score*=.82}else{seen[k]=true}
 }
 sortScores(c)
}
// loadContentSignals shares the request deadline and falls back to lexical
// ranking when a signal read is unavailable. No retry and no extra DB pool.
func loadContentSignals(ctx context.Context,s QualitySource,refs []Revision)map[Revision]QualitySignal{
 if s==nil||len(refs)==0||len(refs)>300{return nil}
 deadline,ok:=ctx.Deadline();if !ok||time.Until(deadline)<60*time.Millisecond{return nil}
 child,cancel:=context.WithTimeout(ctx,40*time.Millisecond);defer cancel()
 got,e:=s.LoadQuality(child,refs);if e!=nil||child.Err()!=nil||len(got)>len(refs){return nil}
 wanted:=make(map[Revision]bool,len(refs));for _,r:=range refs{wanted[r]=true}
 for r,v:=range got{if !wanted[r]||!v.Valid(){return nil}}
 return got
}
func selectCandidates(candidates []scored,site string,limit int)[]Hit{
 out:=make([]Hit,0,limit);deferred:=make([]Hit,0,limit);sites:=map[int64]int{};hosts:=map[string]int{};docs:=map[int64]bool{}
 for _,v:=range candidates{
  if docs[v.hit.DocumentID]{continue};docs[v.hit.DocumentID]=true
  if site==""&&(sites[v.hit.SiteID]>=2||hosts[v.hit.Host]>=2){if len(deferred)<limit{deferred=append(deferred,v.hit)};continue}
  out=append(out,v.hit);sites[v.hit.SiteID]++;hosts[v.hit.Host]++;if len(out)==limit{break}
 }
 for _,h:=range deferred{if len(out)==limit{break};out=append(out,h)}
 return out
}
// PoolCandidate is an offline, independently captured candidate with a
// baseline RRF/lexical/authority score from the same retrieval pool.
type PoolCandidate struct {
 Hit Hit `json:"hit"`
 Score float64 `json:"score"`
 Signal *QualitySignal `json:"signal,omitempty"`
}
// CompareQualityPool shares production scoring and result diversity code.
// This is an offline ranking comparison, not an index or policy verifier.
func CompareQualityPool(pool []PoolCandidate,site string,limit int)([]Hit,[]Hit,error){
 if len(pool)>300||limit<1||limit>50||site!=""&&!validHost(site){return nil,nil,ErrQuery}
 c:=make([]scored,0,len(pool));signals:=map[Revision]QualitySignal{};seen:=map[int64]bool{}
 for _,p:=range pool{
  h:=p.Hit
  if h.DocumentID<=0||h.RevisionID<=0||h.SiteID<=0||!safeHit(h)||site!=""&&h.Host!=site||seen[h.DocumentID]||math.IsNaN(p.Score)||math.IsInf(p.Score,0)||p.Score<=0||p.Score>10{return nil,nil,ErrQuery}
  seen[h.DocumentID]=true;c=append(c,scored{h,p.Score})
  if p.Signal!=nil{if !p.Signal.Valid()||p.Signal.OriginID!=h.SiteID{return nil,nil,ErrQuery};signals[Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID}]=*p.Signal}
 }
 sortScores(c);baseline:=selectCandidates(c,site,limit)
 rerankContent(c,signals);return baseline,selectCandidates(c,site,limit),nil
}
