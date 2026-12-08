package archlab

import (
 "errors"
 "math"
 "sort"
 "time"
)

// Quality evaluates a result list against independent judgments.
// Unjudged IDs have zero gain; recall is pooled, not corpus-wide.
type Quality struct { NDCG, Recall float64 }
func EvaluateQuality(ids []uint64, grades map[uint64]uint8, k int)(Quality,error){
 if k<1||k>100||len(ids)>100||len(grades)>10000{return Quality{},errors.New("quality bounds")}
 ideal:=make([]int,0,len(grades));positive:=0
 for id,g:=range grades{if id==0||g>3{return Quality{},errors.New("invalid judgment")};ideal=append(ideal,int(g));if g>0{positive++}}
 if positive==0{return Quality{},errors.New("no positive judgment")}
 sort.Sort(sort.Reverse(sort.IntSlice(ideal)))
 gain:=func(g int,i int)float64{return float64((uint64(1)<<g)-1)/math.Log2(float64(i+2))}
 var dcg,idcg float64;found:=0;seen:=map[uint64]bool{}
 for i,g:=range ideal{if i>=k{break};idcg+=gain(g,i)}
 for i,id:=range ids{if id==0||seen[id]{return Quality{},errors.New("invalid result ID")};seen[id]=true;if i>=k{continue};g:=grades[id];dcg+=gain(int(g),i);if g>0{found++}}
 return Quality{dcg/idcg,float64(found)/float64(positive)},nil
}

// TimedGovernor is a shadow-only wrapper. Missing, replayed or stale samples
// pause optional starts. Recovery requires consecutive fresh observations.
type TimedGovernor struct { State Governor; Last time.Time }
func(g TimedGovernor) Observe(now,observed time.Time,s ResourceSample)(TimedGovernor,error){
 if now.IsZero()||observed.IsZero()||observed.After(now)||now.Sub(observed)>15*time.Second||(!g.Last.IsZero()&&!observed.After(g.Last)){
  s.Valid=false
 }else{
  if !g.Last.IsZero()&&observed.Sub(g.Last)>15*time.Second{g.State.Healthy=0}
  g.Last=observed
 }
 next,err:=g.State.Step(s);if err!=nil{return TimedGovernor{},err};g.State=next;return g,nil
}
