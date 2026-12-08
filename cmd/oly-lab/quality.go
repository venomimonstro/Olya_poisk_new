package main

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
type qualityJudgment struct {
 Query string `json:"query"`
 Group string `json:"group"`
 Split string `json:"split"`
 Site string `json:"site"`
 Pool []search.PoolCandidate `json:"pool"`
 Grades map[int64]int `json:"grades"`
}
type qualitySummary struct{
 Queries int `json:"queries"`
 BaselineNDCG float64 `json:"baseline_ndcg_at_10"`
 CandidateNDCG float64 `json:"candidate_ndcg_at_10"`
 BaselineRecall float64 `json:"baseline_pooled_recall_at_10"`
 CandidateRecall float64 `json:"candidate_pooled_recall_at_10"`
 Improved,Regressed,Tied int
}
func addQuality(s *qualitySummary,a,b []search.Hit,g map[int64]int){
 ids:=func(h []search.Hit)[]int64{out:=make([]int64,0,len(h));for _,v:=range h{out=append(out,v.DocumentID)};return out}
 n1,r1:=metrics(ids(a),g);n2,r2:=metrics(ids(b),g)
 s.Queries++;s.BaselineNDCG+=n1;s.CandidateNDCG+=n2;s.BaselineRecall+=r1;s.CandidateRecall+=r2
 if n2>n1+1e-9{s.Improved++}else if n1>n2+1e-9{s.Regressed++}else{s.Tied++}
}
func(s qualitySummary)average()qualitySummary{
 if s.Queries>0{n:=float64(s.Queries);s.BaselineNDCG/=n;s.CandidateNDCG/=n;s.BaselineRecall/=n;s.CandidateRecall/=n};return s
}
// Offline paired ranking evaluation: no network, no query logs or
// production data writes. Groups cannot leak from development into holdout.
func qualityLab(ctx context.Context,path string)error{
 start:=time.Now();train,test:=qualitySummary{},qualitySummary{}
 groups:=map[string]string{};queries:=map[string]bool{}
 e:=readLines(path,10000,func(j qualityJudgment)error{
  if e:=ctx.Err();e!=nil{return e}
  if j.Split!="development"&&j.Split!="holdout"||strings.TrimSpace(j.Group)!=j.Group||j.Group==""||len(j.Group)>128||len(j.Grades)>10000{return errors.New("invalid judgment split")}
  p,e:=search.Parse(j.Query);if e!=nil||p.Site!=j.Site{return errors.New("invalid judged query")}
  raw,_:=json.Marshal(p);key:=string(raw);if queries[key]{return errors.New("duplicate query plan")};queries[key]=true
  if prior,ok:=groups[j.Group];ok&&prior!=j.Split{return errors.New("holdout group leakage")};groups[j.Group]=j.Split
  positive:=false;for id,g:=range j.Grades{if id<=0||g<0||g>3{return errors.New("invalid grade")};positive=positive||g>0}
  if !positive{return errors.New("no positive judgment")}
  a,b,e:=search.CompareQualityPool(j.Pool,j.Site,10);if e!=nil{return e}
  // The comparison uses a fixed pool, so retrieval recall is not measured.
  if j.Split=="development"{addQuality(&train,a,b,j.Grades)}else{addQuality(&test,a,b,j.Grades)}
  return nil
 });if e!=nil{return e}
 if train.Queries==0||test.Queries==0{return errors.New("both development and holdout required")}
 report:=map[string]any{"algorithm":"content-quality-v1","development":train.average(),"holdout":test.average(),"judged_queries":train.Queries+test.Queries,"minimum_count_met":train.Queries+test.Queries>=1500&&test.Queries>=300,"elapsed_seconds":time.Since(start).Seconds(),"paired_fixed_pool":true,"production_approved":false}
 enc:=json.NewEncoder(os.Stdout);enc.SetIndent("","  ");return enc.Encode(report)
}
