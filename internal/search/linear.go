package search

import(
 "encoding/json"
 "errors"
 "io"
 "math"
 "strings"
)
const linearVersion="aionet-ltr-v1"
type LinearModel struct{
 Version string `json:"version"`
 Weights [4]float64 `json:"weights"`
}
func(m LinearModel)Valid()bool{
 if m.Version!=linearVersion{return false};sum:=0.0
 for _,v:=range m.Weights{if math.IsNaN(v)||math.IsInf(v,0){return false};sum+=math.Abs(v)}
 return sum<=.1000000001
}
func ParseLinearModel(raw string)(*LinearModel,error){
 if len(raw)>4096{return nil,ErrQuery}
 // Decode a slice first: fixed-size arrays silently truncate excess fields.
 var v struct{Version string `json:"version"`;Weights []float64 `json:"weights"`}
 d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields();var extra any
 if d.Decode(&v)!=nil||d.Decode(&extra)!=io.EOF||len(v.Weights)!=4{return nil,ErrQuery}
 m:=&LinearModel{Version:v.Version};copy(m.Weights[:],v.Weights)
 if !m.Valid(){return nil,ErrQuery};return m,nil
}
// Features are bounded [0,1], no user identity, query history, external
// requests, or engine score scales. Explicit exact/phrase retrieval still
// belongs to the underlying engine. Ranking is not an eligibility gate.
func linearFeatures(p Plan,h Hit)[4]float64{
 title,snippet:=rankTokens(h.Title),rankTokens(h.Snippet)
 var best [4]float64
 for _,b:=range p.Branches{
  wanted:=map[string]bool{};var seq []string
  for _,t:=range b{w:=strings.Fields(t.Text);seq=append(seq,w...);for _,v:=range w{wanted[v]=true}}
  f:=[4]float64{coverage(wanted,title),coverage(wanted,snippet),0,0}
  if containsSequence(title,seq){f[2]=1}
  if len(title)>0{n:=0;for _,w:=range title{if wanted[w]{n++}};f[3]=float64(n)/float64(len(title))}
  for i:=range best{if f[i]>best[i]{best[i]=f[i]}}
 }
 return best
}
func linearScore(m LinearModel,f [4]float64)float64{
 v:=0.0;for i,w:=range m.Weights{v+=w*f[i]};return v
}
func rerankLinear(c []scored,p Plan,m *LinearModel){
 if m==nil||!m.Valid(){return}
 sortScores(c)
 // Preserve all candidates and a bounded CPU budget. Never touch score
 // outside the first 50, and keep existing diversity/final policy checks.
 n:=min(50,len(c))
 for i:=0;i<n;i++{c[i].score*=1+linearScore(*m,linearFeatures(p,c[i].hit))}
 sortScores(c)
}
type LinearExample struct{Better,Worse [4]float64}
// LinearPairs constructs at most 64 deterministic pairs from independent
// graded results. Only explicitly judged IDs qualify.
func LinearPairs(raw string,pool []PoolCandidate,grades map[int64]int)([]LinearExample,error){
 p,e:=Parse(raw);if e!=nil{return nil,e}
 if _,_,e=CompareQualityPool(pool,p.Site,10);e!=nil{return nil,e}
 for _,g:=range grades{if g<0||g>3{return nil,ErrQuery}}
 features:=make(map[int64][4]float64,len(pool));for _,v:=range pool{features[v.Hit.DocumentID]=linearFeatures(p,v.Hit)}
 out:=make([]LinearExample,0,64)
 for _,a:=range pool{
  ag,ok:=grades[a.Hit.DocumentID];if !ok{continue}
  if ag<0||ag>3{return nil,ErrQuery}
  for _,b:=range pool{
   bg,ok:=grades[b.Hit.DocumentID];if !ok{continue}
   if bg<0||bg>3{return nil,ErrQuery}
   if ag>bg{out=append(out,LinearExample{features[a.Hit.DocumentID],features[b.Hit.DocumentID]});if len(out)==64{return out,nil}}
  }
 }
 return out,nil
}
// TrainLinear uses a small fixed pairwise logistic model, deterministic
// gradient updates, L1 projection and no holdout data. No training in serving.
func TrainLinear(pairs []LinearExample)(LinearModel,error){
 m:=LinearModel{Version:linearVersion}
 if len(pairs)<1||len(pairs)>64000{return m,errors.New("training pair budget")}
 for _,p:=range pairs{for _,f:=range [][4]float64{p.Better,p.Worse}{for _,v:=range f{if math.IsNaN(v)||math.IsInf(v,0)||v<0||v>1{return m,ErrQuery}}}}
 for epoch:=0;epoch<8;epoch++{
  for _,p:=range pairs{
   margin:=linearScore(m,p.Better)-linearScore(m,p.Worse)
   g:=.002/(1+math.Exp(margin))
   norm:=0.0;for i:=range m.Weights{m.Weights[i]=.999*m.Weights[i]+g*(p.Better[i]-p.Worse[i]);norm+=math.Abs(m.Weights[i])}
   if norm>.1{for i:=range m.Weights{m.Weights[i]*=.1/norm}}
  }
 }
 return m,nil
}
func CompareLinearPool(raw string,pool []PoolCandidate,m LinearModel)([]Hit,[]Hit,error){
 p,e:=Parse(raw);if e!=nil||!m.Valid(){return nil,nil,ErrQuery}
 if _,_,e=CompareQualityPool(pool,p.Site,10);e!=nil{return nil,nil,e}
 c:=make([]scored,0,len(pool));signals:=map[Revision]QualitySignal{}
 for _,v:=range pool{c=append(c,scored{v.Hit,v.Score});if v.Signal!=nil{signals[Revision{DocumentID:v.Hit.DocumentID,RevisionID:v.Hit.RevisionID}]=*v.Signal}}
 rerankContent(c,signals);base:=selectCandidates(c,p.Site,10)
 rerankLinear(c,p,&m);return base,selectCandidates(c,p.Site,10),nil
}
