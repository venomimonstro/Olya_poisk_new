package siterank

import "context"

// EvaluateIncremental uses the same PSL grouping, independent-edge rules,
// origin exclusions, evidence fingerprint and confidence as Evaluate.
func EvaluateIncremental(ctx context.Context,s Snapshot,prior *Checkpoint,compare bool)(Diagnostic,*Checkpoint,DeltaStats,error){
 var next *Checkpoint;stats:=DeltaStats{Mode:"empty_graph"}
 d,e:=evaluateWith(ctx,s,func(c context.Context,sites []Site,edges []Edge)(Report,error){
  r,n,st,e:=Incremental(c,sites,edges,s.Version,s.ObservedAt,prior,compare);next=n;stats=st;return r,e
 })
 if e!=nil{return Diagnostic{},nil,stats,e};return d,next,stats,nil
}
