// Package siterank calculates a bounded site-level link authority signal.
package siterank

import (
 "context"
 "errors"
 "math"
 "sort"
)

const MaxSites = 100000
const MaxEdges = 1000000

type Site struct{ ID int64; ObservedPages int }
type Edge struct{ From,To int64 }
type Score struct{ SiteID int64; PageRank, LinkPercentile, Confidence, EffectiveAuthority float64; Inlinks int }
type Report struct{ Scores []Score; UniqueEdges,Iterations int; Residual float64; Converged bool }
type arc struct{from,to int}

// Calculate uses distinct site-to-site edges, ignoring self-links. Edge inputs
// must already satisfy current link/policy rules; link counts are not trust.
// Memory O(V+E), work O(E log E + iterations*(V+E)).
func Calculate(ctx context.Context,sites []Site,edges []Edge)(Report,error){
 var report Report
 n:=len(sites)
 if n<1||n>MaxSites||len(edges)>MaxEdges{return report,errors.New("graph capacity exceeded")}
 nodes:=append([]Site(nil),sites...);sort.Slice(nodes,func(i,j int)bool{return nodes[i].ID<nodes[j].ID})
 index:=make(map[int64]int,n)
 for i,s:=range nodes{if s.ID<=0||s.ObservedPages<0||(i>0&&nodes[i-1].ID==s.ID){return report,errors.New("invalid site registry")};index[s.ID]=i}
 arcs:=make([]arc,0,len(edges))
 for i,e:=range edges{
  if i%4096==0&&ctx.Err()!=nil{return report,ctx.Err()}
  a,ok:=index[e.From];b,yes:=index[e.To];if !ok||!yes{return report,errors.New("edge outside graph")};if a!=b{arcs=append(arcs,arc{a,b})}
 }
 sort.Slice(arcs,func(i,j int)bool{if arcs[i].from==arcs[j].from{return arcs[i].to<arcs[j].to};return arcs[i].from<arcs[j].from})
 if ctx.Err()!=nil{return report,ctx.Err()}
 distinct:=arcs[:0]
 for _,a:=range arcs{if len(distinct)==0||distinct[len(distinct)-1]!=a{distinct=append(distinct,a)}}
 out,in:=make([]int,n),make([]int,n)
 for _,a:=range distinct{out[a.from]++;in[a.to]++}
 rank,next:=make([]float64,n),make([]float64,n)
 for i:=range rank{rank[i]=1/float64(n)}
 const damping=.85
 for step:=1;step<=80;step++{
  if ctx.Err()!=nil{return Report{},ctx.Err()}
  dangling:=0.0
  for i,v:=range rank{if out[i]==0{dangling+=v}}
  base:=(1-damping+damping*dangling)/float64(n)
  for i:=range next{next[i]=base}
  for _,a:=range distinct{next[a.to]+=damping*rank[a.from]/float64(out[a.from])}
  residual:=0.0;sum:=0.0
  for _,v:=range next{sum+=v}
  if sum<=0||math.IsNaN(sum)||math.IsInf(sum,0){return Report{},errors.New("invalid rank mass")}
  for i:=range next{next[i]/=sum;residual+=math.Abs(next[i]-rank[i])}
  rank,next=next,rank;report.Iterations=step;report.Residual=residual
  if residual<=1e-8{report.Converged=true;break}
 }
 report.UniqueEdges=len(distinct)
 return scoreRanks(ctx,nodes,rank,in,report)
}

func scoreRanks(ctx context.Context,nodes []Site,rank []float64,in []int,report Report)(Report,error){
 n:=len(nodes)
 // Percentile ties get their midpoint. Unknown/weakly observed sites stay
 // near neutral instead of receiving an arbitrary zero or top score.
 order:=make([]int,n);for i:=range order{order[i]=i}
 sort.Slice(order,func(i,j int)bool{return rank[order[i]]<rank[order[j]]})
 percentile:=make([]float64,n)
 for i:=0;i<n;{
  j:=i+1;for j<n&&math.Abs(rank[order[j]]-rank[order[i]])<=1e-12{j++}
  v:=.5;if n>1{v=float64(i+j-1)/(2*float64(n-1))}
  for _,k:=range order[i:j]{percentile[k]=v};i=j
 }
 report.Scores=make([]Score,n)
 for i,s:=range nodes{
  confidence:=(1-math.Exp(-float64(in[i])/5))*(1-math.Exp(-float64(s.ObservedPages)/10))
  authority:=.5+confidence*(percentile[i]-.5)
  report.Scores[i]=Score{s.ID,rank[i],percentile[i],confidence,authority,in[i]}
 }
 if ctx.Err()!=nil{return Report{},ctx.Err()};return report,nil
}
