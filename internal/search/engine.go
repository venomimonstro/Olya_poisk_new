package search

import (
 "context"
 "errors"
 "math"
 "net/url"
 "sort"
 "strings"
 "time"
 "unicode"
 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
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
type Engine struct{ backend Backend; policy Policy; slots chan struct{} }
var ErrBusy=errors.New("search overloaded")
var ErrUnavailable=errors.New("search unavailable")
func New(backend Backend,policy Policy,concurrency int)(*Engine,error){
 if backend==nil||policy==nil||concurrency<1||concurrency>32{return nil,ErrUnavailable}
 return &Engine{backend,policy,make(chan struct{},concurrency)},nil
}
type scored struct{hit Hit; score float64}
// Search uses an initial RRF ranking baseline, not a calibrated relevance model.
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
 select{case e.slots<-struct{}{}:defer func(){<-e.slots}();default:return nil,ErrBusy}
 ctx,cancel:=context.WithTimeout(ctx,500*time.Millisecond);defer cancel()
 merged:=map[Revision]scored{}
 for _,branch:=range p.Branches{
  bctx,stop:=context.WithTimeout(ctx,130*time.Millisecond)
  hits,err:=e.backend.Retrieve(bctx,branch,p.Excluded,p.Site,100);expired:=bctx.Err()!=nil;stop()
  if expired||err!=nil||len(hits)>100||ctx.Err()!=nil{return nil,ErrUnavailable}
  seen:=map[Revision]bool{}
  for i,h:=range hits{
   if h.DocumentID<=0||h.RevisionID<=0||h.SiteID<=0||!safeHit(h)||p.Site!=""&&h.Host!=p.Site{continue}
   if origin!=""{u,err:=url.Parse(h.URL);if err!=nil||u.Scheme+"://"+u.Host!=origin{continue}}
   k:=Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID};if seen[k]{continue};seen[k]=true
   v:=merged[k];v.hit=h;v.score+=1/float64(61+i);merged[k]=v
  }
 }
 candidates:=make([]scored,0,len(merged));for _,v:=range merged{
  // Small, bounded title match boost. Never substitutes for candidate retrieval.
  v.score*=1+.10*titleCoverage(p,v.hit.Title);candidates=append(candidates,v)
 }
 sort.Slice(candidates,func(i,j int)bool{a,b:=candidates[i],candidates[j];if a.score==b.score{if a.hit.DocumentID==b.hit.DocumentID{return a.hit.RevisionID>b.hit.RevisionID};return a.hit.DocumentID<b.hit.DocumentID};return a.score>b.score})
 refs:=make([]Revision,len(candidates));for i,v:=range candidates{refs[i]=Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID}}
 allowed,err:=e.policy.Check(refs);if err!=nil||len(allowed)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 out:=make([]Hit,0,10);deferred:=make([]Hit,0,10);sites:=map[int64]int{};docs:=map[int64]bool{}
 for i,v:=range candidates{
  if !allowed[i]||docs[v.hit.DocumentID]{continue};docs[v.hit.DocumentID]=true
  if p.Site==""&&sites[v.hit.SiteID]>=2{if len(deferred)<10{deferred=append(deferred,v.hit)};continue}
  out=append(out,v.hit);sites[v.hit.SiteID]++;if len(out)==10{break}
 }
 for _,h:=range deferred{if len(out)==10{break};out=append(out,h)}
 refs=refs[:0];for _,h:=range out{refs=append(refs,Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID})}
 allowed,err=e.policy.Check(refs);if err!=nil||len(allowed)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 final:=out[:0];for i,h:=range out{if allowed[i]{final=append(final,h)}}
 return final,nil
}
func titleCoverage(p Plan,title string)float64{
 words:=map[string]bool{};for _,w:=range strings.FieldsFunc(strings.ToLower(title),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)}){words[w]=true}
 best:=0.0;for _,b:=range p.Branches{n,m:=0,0;for _,t:=range b{for _,w:=range strings.Fields(t.Text){n++;if words[w]{m++}}};if n>0{best=math.Max(best,float64(m)/float64(n))}}
 return best
}
func safeHit(h Hit)bool{
 if !validHost(h.Host)||len(h.URL)>4096||len(h.Title)>8192||len(h.Snippet)>2048{return false}
 u,err:=url.Parse(h.URL);return err==nil&&u.User==nil&&u.Opaque==""&&(u.Scheme=="https"||u.Scheme=="http")&&u.Hostname()==h.Host&&(u.Port()==""||u.Scheme=="https"&&u.Port()=="443"||u.Scheme=="http"&&u.Port()=="80")
}
