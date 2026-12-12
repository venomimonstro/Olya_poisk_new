package search

import (
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "context"
 "errors"
 "log"
 "net/url"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
 "github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
)

type Hit struct {
 DocumentID int64 `json:"document_id"`
 RevisionID int64 `json:"revision_id"`
 SiteID int64 `json:"site_id"`
 Host string `json:"host"`
 URL string `json:"url"`
 Title string `json:"title"`
 Snippet string `json:"snippet"`
}
type Revision = publication.RevisionRef
type Backend interface { Retrieve(context.Context,[]Term,[]Term,string,int)([]Hit,error) }
type Policy interface { Check([]Revision)([]bool,error) }
type Engine struct{ backend Backend; policy Policy; slots chan struct{}; cache *candidateCache; authority *rankprofile.Store; lexicon *Lexicon; quality QualitySource; linear *LinearModel; presentation PresentationSource; tuning *TuningCache; webVocabulary *WebVocabulary; duplicates DuplicateSource; feedback *Feedback }
// SetFeedback is configured before serving. Observation mode has no ranking effect.
func(e *Engine) SetFeedback(f *Feedback){e.feedback=f}
// SetQualitySource configures the optional profile once before startup.
func(e *Engine) SetQualitySource(s QualitySource){e.quality=s}
// SetLinearModel is used only during private bootstrap; copy immutable weights.
func(e *Engine) SetLinearModel(m *LinearModel)error{if m==nil{e.linear=nil;return nil};if !m.Valid(){return ErrQuery};v:=*m;e.linear=&v;return nil}
// SetLexicon is used once during bootstrap, before serving requests.
func(e *Engine) SetLexicon(l *Lexicon){e.lexicon=l}
var ErrBusy=errors.New("search overloaded")
var ErrUnavailable=errors.New("search unavailable")
func New(backend Backend,policy Policy,concurrency int)(*Engine,error){
 return NewWithProfile(backend,policy,concurrency,nil)
}

// NewWithProfile opts into a bounded public ranking hint, never a policy.
func NewWithProfile(backend Backend,policy Policy,concurrency int,authority *rankprofile.Profile)(*Engine,error){
 return NewWithProfileStore(backend,policy,concurrency,rankprofile.NewStore(authority))
}

// NewWithProfileStore allows a supervised loader to swap immutable hints.
func NewWithProfileStore(backend Backend,policy Policy,concurrency int,authority *rankprofile.Store)(*Engine,error){
 if backend==nil||policy==nil||concurrency<1||concurrency>32{return nil,ErrUnavailable}
 return &Engine{backend:backend,policy:policy,slots:make(chan struct{},concurrency),cache:newCandidateCache(),authority:authority},nil
}
type scored struct{hit Hit; score float64}
// Search uses bounded lexical reranking of distinct RRF branches, not a calibrated relevance model.
// A failed branch or stale publication snapshot fails the entire request.
func(e *Engine) Search(ctx context.Context,raw string)([]Hit,error){
 p,err:=Parse(raw);if err!=nil{return nil,err}
 return e.execute(ctx,p,"")
}

// SearchOrigin forces the server-verified exact HTTPS property scope.
// The user can narrow the query but cannot replace the authorization scope.
func(e *Engine) SearchOrigin(ctx context.Context,raw,origin string)([]Hit,error){
 u,err:=url.Parse(origin)
 if err!=nil||u.Scheme!="https"||u.User!=nil||u.Path!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Port()!=""||!validHost(u.Host)||origin!="https://"+u.Host{return nil,ErrQuery}
 p,err:=Parse(raw);if err!=nil{return nil,err}
 if p.Site!=""&&p.Site!=u.Host{return nil,ErrQuery}
 p.Site=u.Host
 return e.execute(ctx,p,origin)
}
func(e *Engine) execute(ctx context.Context,p Plan,origin string)([]Hit,error){
 return e.executeWindow(ctx,p,origin,PageSize)
}

// executeWindow shares the existing bounded retrieval and publication checks.
// A larger output window never increases the per-branch retrieval limit.
func(e *Engine) executeWindow(ctx context.Context,p Plan,origin string,limit int)([]Hit,error){
 return e.executeWithCache(ctx,p,origin,limit,false)
}

func(e *Engine) executeWithCache(ctx context.Context,p Plan,origin string,limit int,useCache bool)([]Hit,error){
 if limit<1||limit>PageSize*MaxPages||useCache&&origin!=""{return nil,ErrQuery}
 select{case e.slots<-struct{}{}:defer func(){<-e.slots}();default:return nil,ErrBusy}
 ctx,cancel:=context.WithTimeout(ctx,500*time.Millisecond);defer cancel()
 // Keep bounded retrieval order until the authoritative publication check.
 // Stale, hidden and duplicate rows must not consume reciprocal-rank slots.
 type branchHits struct{terms []Term;refs []Revision}
 branches:=make([]branchHits,0,len(p.Branches))
 records:=make(map[Revision]Hit)
 refs:=make([]Revision,0,100*len(p.Branches))
 distinct:=distinctBranches(p.Branches)
 started:=time.Now();var key cacheKey;var batches [][]Hit;cached:=false
 if useCache&&e.cache!=nil{key=candidateKey(p);batches,cached=e.cache.get(key,started)}
 if !cached{
  batches=make([][]Hit,0,len(distinct))
  for _,branch:=range distinct{
   bctx,stop:=context.WithTimeout(ctx,130*time.Millisecond)
   hits,err:=e.backend.Retrieve(bctx,branch,p.Excluded,p.Site,100);expired:=bctx.Err()!=nil;stop()
   if expired||err!=nil||len(hits)>100||ctx.Err()!=nil{log.Printf("search retrieval failed: timeout=%t error=%v",expired,err);return nil,ErrUnavailable}
   batches=append(batches,hits)
  }
 }
 if len(batches)!=len(distinct)||ctx.Err()!=nil{return nil,ErrUnavailable}
 for i,branch:=range distinct{
  hits:=batches[i]
  seen:=map[Revision]bool{}
  batch:=branchHits{terms:branch,refs:make([]Revision,0,len(hits))}
  for _,h:=range hits{
   if h.DocumentID<=0||h.RevisionID<=0||h.SiteID<=0||!safeHit(h)||p.Site!=""&&h.Host!=p.Site{continue}
   if document.SafetyReason(h.Title,"",h.Snippet).Rejected(){continue}
   if useCache&&document.KeywordListTitle(h.Title){continue}
   if origin!=""{u,err:=url.Parse(h.URL);if err!=nil||u.Scheme+"://"+u.Host!=origin{continue}}
   k:=Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID}
   if prior,ok:=records[k];ok{if prior!=h{return nil,ErrUnavailable}}else{records[k]=h;refs=append(refs,k)}
   if seen[k]{continue};seen[k]=true;batch.refs=append(batch.refs,k)
  }
  branches=append(branches,batch)
 }
 allowed,err:=e.policy.Check(refs);if err!=nil||len(allowed)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 for i,k:=range refs{if !allowed[i]{delete(records,k)}}
 merged:=make(map[Revision]scored,len(records))
 for _,batch:=range branches{
  profile:=prepareQuality(batch.terms)
  rank:=0
  for _,k:=range batch.refs{
   h,ok:=records[k];if !ok{continue}
   v:=merged[k];v.hit=h;v.score+=profile.score(h)/float64(61+rank);merged[k]=v;rank++
  }
 }
 if ctx.Err()!=nil{return nil,ErrUnavailable}
 var authority *rankprofile.Profile
 if useCache{
  profile:=e.authority.Current()
  if versions,ok:=e.policy.(interface{RankVersion()(int64,bool)});ok{
   if version,fresh:=versions.RankVersion();fresh&&profile.Active(version,time.Now()){authority=profile}
  }
 }
 candidates:=make([]scored,0,len(merged))
 for _,v:=range merged{
  if authority!=nil{v.score*=authority.Multiplier(v.hit.Host)}
  if useCache&&e.feedback!=nil{v.score*=e.feedback.Multiplier(v.hit.Host,started)}
  candidates=append(candidates,v)
 }
 // Only public web ranking opts in. Exact API/property semantics remain unchanged.
 if useCache&&e.quality!=nil{
  qrefs:=make([]Revision,0,len(candidates))
  for _,v:=range candidates{qrefs=append(qrefs,Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID})}
  rerankContent(candidates,loadContentSignals(ctx,e.quality,qrefs))
 }else{sortScores(candidates)}
 if useCache&&e.linear!=nil{rerankLinear(candidates,p,e.linear)}
 if useCache&&e.presentation!=nil{candidates=e.rerankPresentation(ctx,p,candidates)}else if useCache{candidates=filterTopical(p,filterObjectCandidates(ctx,p,candidates))}
 if useCache{out:=candidates[:0];for _,v:=range candidates{if e.presentation!=nil||navigationEvidence(ctx,v.hit,Presentation{}){if e.presentation==nil{v.score*=coherentWeight(ctx,p,v.hit,Presentation{})*navigationWeight(ctx,v.hit)};out=append(out,v)}};candidates=out;if e.presentation==nil{sortScores(candidates)}}
 if useCache&&e.duplicates!=nil&&p.Site==""{candidates=deduplicateWindow(ctx,e.duplicates,candidates)}
 var out []Hit
 if useCache&&e.presentation!=nil&&strictBrandQuery(p){out=selectTopicalBrand(candidates,p,limit)}else{out=selectCandidates(candidates,p.Site,limit)}
 refs=refs[:0];for _,h:=range out{refs=append(refs,Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID})}
 allowed,err=e.policy.Check(refs);if err!=nil||len(allowed)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 final:=out[:0];for i,h:=range out{if allowed[i]{final=append(final,h)}}
 if useCache&&!cached&&e.cache!=nil&&len(final)>0{e.cache.put(key,batches,started,time.Now())}
 if ctx.Err()!=nil{return nil,ErrUnavailable}
 return final,nil
}
func safeHit(h Hit)bool{
 if !validHost(h.Host)||len(h.URL)>4096||len(h.Title)>8192||len(h.Snippet)>2048{return false}
 u,err:=url.Parse(h.URL);return err==nil&&u.User==nil&&u.Opaque==""&&(u.Scheme=="https"||u.Scheme=="http")&&u.Hostname()==h.Host&&(u.Port()==""||u.Scheme=="https"&&u.Port()=="443"||u.Scheme=="http"&&u.Port()=="80")
}
