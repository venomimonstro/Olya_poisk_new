package siterank

import (
 "context"
 "errors"
 "math"
 "sort"
 "time"
)

const checkpointSchema=1
const maxCheckpointOrigins=10000
const maxCheckpointEdges=100000
const dampingFactor=.85
const rankTolerance=1e-8

// Checkpoint is only a private computation hint, never a permission or
// publication artifact. CSR stores one uint32 destination per distinct arc.
type Checkpoint struct {
 Schema int `json:"schema"`
 Version int64 `json:"publication_version"`
 ObservedAt time.Time `json:"observed_at"`
 Runs int `json:"runs_since_reference"`
 IDs []int64 `json:"ids"`
 Offsets []uint32 `json:"offsets"`
 Targets []uint32 `json:"targets"`
 Rank []float64 `json:"rank"`
}
type DeltaStats struct {
 Mode string `json:"mode"`
 ChangedRows int `json:"changed_rows"`
 AddedEdges int `json:"added_edges"`
 RemovedEdges int `json:"removed_edges"`
 PushWork int `json:"push_work"`
 FullPasses int `json:"full_passes"`
 Residual float64 `json:"residual"`
 ReferenceChecked bool `json:"reference_checked"`
 ReferenceL1 float64 `json:"reference_l1"`
 ReferenceAuthorityMax float64 `json:"reference_authority_max"`
 CandidateNanos int64 `json:"candidate_ns"`
 ReferenceNanos int64 `json:"reference_ns"`
}
func finite(v float64)bool{return !math.IsNaN(v)&&!math.IsInf(v,0)}
func(c *Checkpoint) valid()bool{
 if c==nil||c.Schema!=checkpointSchema||c.Version<0||c.ObservedAt.IsZero()||c.Runs<0||c.Runs>7{return false}
 n:=len(c.IDs)
 if n<1||n>maxCheckpointOrigins||len(c.Rank)!=n||len(c.Offsets)!=n+1||len(c.Targets)>maxCheckpointEdges||c.Offsets[0]!=0||int(c.Offsets[n])!=len(c.Targets){return false}
 sum:=0.0
 for i,id:=range c.IDs{
  if id<=0||i>0&&id<=c.IDs[i-1]||!finite(c.Rank[i])||c.Rank[i]<0||c.Rank[i]>1||c.Offsets[i]>c.Offsets[i+1]||int(c.Offsets[i+1])>len(c.Targets){return false}
  sum+=c.Rank[i]
  row:=c.Targets[c.Offsets[i]:c.Offsets[i+1]]
  for j,v:=range row{if int(v)>=n||int(v)==i||j>0&&v<=row[j-1]{return false}}
 }
 return math.Abs(sum-1)<=1e-8
}
type compactGraph struct{nodes []Site;ids []int64;offsets,targets []uint32;in []int}
func compact(ctx context.Context,sites []Site,edges []Edge)(compactGraph,error){
 var g compactGraph
 n:=len(sites)
 if n<1||n>maxCheckpointOrigins||len(edges)>maxCheckpointEdges{return g,errors.New("incremental graph capacity")}
 g.nodes=append([]Site(nil),sites...)
 sort.Slice(g.nodes,func(i,j int)bool{return g.nodes[i].ID<g.nodes[j].ID})
 idx:=make(map[int64]uint32,n);g.ids=make([]int64,n);g.in=make([]int,n)
 for i,s:=range g.nodes{
  if s.ID<=0||s.ObservedPages<0||i>0&&s.ID==g.ids[i-1]{return compactGraph{},errors.New("invalid nodes")}
  idx[s.ID]=uint32(i);g.ids[i]=s.ID
 }
 keys:=make([]uint64,0,len(edges))
 for i,e:=range edges{
  if i%4096==0&&ctx.Err()!=nil{return compactGraph{},ctx.Err()}
  a,ok:=idx[e.From];b,yes:=idx[e.To];if !ok||!yes{return compactGraph{},errors.New("edge outside graph")};if a!=b{keys=append(keys,uint64(a)<<32|uint64(b))}
 }
 sort.Slice(keys,func(i,j int)bool{return keys[i]<keys[j]})
 g.offsets=make([]uint32,n+1);g.targets=make([]uint32,0,len(keys))
 var prev uint64
 for i,k:=range keys{
  if i>0&&k==prev{continue};prev=k
  from,to:=uint32(k>>32),uint32(k)
  g.offsets[from+1]++;g.targets=append(g.targets,to);g.in[to]++
 }
 for i:=1;i<len(g.offsets);i++{g.offsets[i]+=g.offsets[i-1]}
 if e:=ctx.Err();e!=nil{return compactGraph{},e};return g,nil
}
func(g compactGraph) row(i int)[]uint32{return g.targets[g.offsets[i]:g.offsets[i+1]]}
func(g compactGraph) apply(x,y []float64){
 dangling:=0.0
 for i,v:=range x{if g.offsets[i]==g.offsets[i+1]{dangling+=v}}
 base:=(1-dampingFactor+dampingFactor*dangling)/float64(len(x))
 for i:=range y{y[i]=base}
 for i,v:=range x{row:=g.row(i);if len(row)>0{share:=dampingFactor*v/float64(len(row));for _,j:=range row{y[j]+=share}}}
}
func sameIDs(a,b []int64)bool{if len(a)!=len(b){return false};for i,v:=range a{if v!=b[i]{return false}};return true}
func(g compactGraph) delta(c *Checkpoint,s *DeltaStats){
 for i:=range g.ids{
  a,b:=c.Targets[c.Offsets[i]:c.Offsets[i+1]],g.row(i)
  added,removed:=0,0
  for len(a)>0&&len(b)>0{switch{case a[0]==b[0]:a=a[1:];b=b[1:];case a[0]<b[0]:removed++;a=a[1:];default:added++;b=b[1:]}}
  added+=len(b);removed+=len(a)
  if added+removed>0{s.ChangedRows++};s.AddedEdges+=added;s.RemovedEdges+=removed
 }
}
func normalizeRank(x []float64)bool{
 sum:=0.0;for _,v:=range x{if !finite(v)||v<0{return false};sum+=v}
 if !finite(sum)||sum<=0{return false}
 for i:=range x{x[i]/=sum};return true
}
// Local residual pushes use the current graph. Dangling residual would
// affect every vertex: leave it for bounded global refinement. Signed
// residuals are allowed; negative mass or numerical failure triggers fallback.
func(g compactGraph) push(ctx context.Context,x []float64,s *DeltaStats)bool{
 n:=len(x);r:=make([]float64,n);g.apply(x,r);s.FullPasses++
 q:=make([]int,n);queued:=make([]bool,n);head,tail,count:=0,0,0
 eps:=rankTolerance/float64(n)
 enqueue:=func(i int){if !queued[i]&&len(g.row(i))>0&&math.Abs(r[i])>eps{q[tail]=i;tail=(tail+1)%n;count++;queued[i]=true}}
 for i:=range r{r[i]-=x[i];enqueue(i)}
 budget:=2*(n+len(g.targets))
 for count>0{
  if ctx.Err()!=nil{return false}
  i:=q[head];head=(head+1)%n;count--;queued[i]=false
  row:=g.row(i);cost:=1+len(row);if s.PushWork+cost>budget{break}
  v:=r[i];if math.Abs(v)<=eps{continue}
  if x[i]+v<0||!finite(x[i]+v){return false}
  x[i]+=v;r[i]=0;s.PushWork+=cost
  share:=dampingFactor*v/float64(len(row))
  for _,j:=range row{r[j]+=share;enqueue(int(j))}
 }
 return normalizeRank(x)
}
func(g compactGraph) refine(ctx context.Context,x []float64,s *DeltaStats)(Report,error){
 next:=make([]float64,len(x));report:=Report{UniqueEdges:len(g.targets)}
 for step:=1;step<=80;step++{
  if e:=ctx.Err();e!=nil{return Report{},e}
  g.apply(x,next);s.FullPasses++
  if !normalizeRank(next){return Report{},errors.New("invalid rank mass")}
  residual:=0.0;for i,v:=range next{residual+=math.Abs(v-x[i])}
  report.Iterations=step;report.Residual=residual
  if residual<=rankTolerance{
   // Return x, whose fixed-point residual was actually measured, rather
   // than an unmeasured vector. Keep baseline's scoring/tie semantics.
   report.Converged=true;s.Residual=residual
   return scoreRanks(ctx,g.nodes,x,g.in,report)
  }
  x,next=next,x
 }
 return Report{},errors.New("incremental rank did not converge")
}
func(g compactGraph) checkpoint(r Report,version int64,at time.Time,runs int)*Checkpoint{
 x:=make([]float64,len(r.Scores));for i,v:=range r.Scores{x[i]=v.PageRank}
 return &Checkpoint{Schema:checkpointSchema,Version:version,ObservedAt:at,Runs:runs,IDs:g.ids,Offsets:g.offsets,Targets:g.targets,Rank:x}
}
// Incremental always receives the complete current, policy-filtered grouped
// graph. Only the numerical solution is incremental, not evidence loading.
// Full reference is mandatory at least every eighth successful run.
func Incremental(ctx context.Context,sites []Site,edges []Edge,version int64,at time.Time,prior *Checkpoint,compare bool)(Report,*Checkpoint,DeltaStats,error){
 var stats DeltaStats
 if version<0||at.IsZero(){return Report{},nil,stats,errors.New("invalid snapshot metadata")}
 g,e:=compact(ctx,sites,edges);if e!=nil{return Report{},nil,stats,e}
 reference:=func()(Report,error){
  start:=time.Now();r,e:=Calculate(ctx,sites,edges);stats.ReferenceNanos=time.Since(start).Nanoseconds();stats.ReferenceChecked=true
  if e==nil&&!r.Converged{e=errors.New("reference did not converge")};return r,e
 }
 full:=func(mode string)(Report,*Checkpoint,DeltaStats,error){
  stats.Mode=mode;r,e:=reference();if e!=nil{return Report{},nil,stats,e};stats.Residual=r.Residual
  return r,g.checkpoint(r,version,at,0),stats,nil
 }
 if prior.valid()&&(prior.Version>version||!at.After(prior.ObservedAt)){return Report{},nil,stats,errors.New("checkpoint clock or publication rollback; review reset")}
 if !prior.valid()||at.Sub(prior.ObservedAt)>24*time.Hour||!sameIDs(prior.IDs,g.ids){return full("full_reset")}
 g.delta(prior,&stats)
 if stats.ChangedRows*10>len(g.ids)||stats.AddedEdges+stats.RemovedEdges>max(16,len(g.targets)/10){return full("full_large_delta")}
 start:=time.Now()
 x:=append([]float64(nil),prior.Rank...)
 if stats.ChangedRows>0&&!g.push(ctx,x,&stats){return full("full_numerical_fallback")}
 candidate,e:=g.refine(ctx,x,&stats);stats.CandidateNanos=time.Since(start).Nanoseconds()
 if e!=nil{if ctx.Err()!=nil{return Report{},nil,stats,ctx.Err()};return full("full_numerical_fallback")}
 stats.Mode="incremental";if stats.ChangedRows==0{stats.Mode="unchanged_graph"}
 runs:=prior.Runs+1
 if compare||runs>=8{
  ref,e:=reference();if e!=nil{return Report{},nil,stats,e}
  for i,v:=range ref.Scores{a:=candidate.Scores[i];stats.ReferenceL1+=math.Abs(v.PageRank-a.PageRank);stats.ReferenceAuthorityMax=math.Max(stats.ReferenceAuthorityMax,math.Abs(v.EffectiveAuthority-a.EffectiveAuthority))}
  runs=0
  // Near ties may reorder despite a small numerical residual. Reject an
  // excessive authority deviation, even when the rank mass is accurate.
  if stats.ReferenceL1>2e-7||stats.ReferenceAuthorityMax>.02{stats.Mode="full_reference_fallback";stats.Residual=ref.Residual;return ref,g.checkpoint(ref,version,at,0),stats,nil}
 }
 return candidate,g.checkpoint(candidate,version,at,runs),stats,nil
}
