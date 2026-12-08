package main
import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "strings"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
 "github.com/venomimonstro/Olya_poisk_new/internal/shardroute"
)
func planShards(path string)error{
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,(1<<20)+1));if e!=nil||len(raw)>1<<20{return errors.New("movement input limit")}
 var v struct{Old,Next shardroute.Layout;IDs []int64}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields();var extra any
 if d.Decode(&v)!=nil||d.Decode(&extra)!=io.EOF{return errors.New("invalid movement input")}
 result,e:=shardroute.PlanPage(v.Old,v.Next,v.IDs);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"plan":result,"mutated":false,"production_approved":false})
}
func linearLab(ctx context.Context,path string)error{
 groups:=map[string]string{};queries:=map[string]bool{}
 pairs:=make([]search.LinearExample,0,64000)
 var model search.LinearModel;fitted:=false;development:=0;test:=qualitySummary{}
 e:=readLines(path,3000,func(j qualityJudgment)error{
  if e:=ctx.Err();e!=nil{return e}
  if j.Split!="development"&&j.Split!="holdout"||j.Group==""||strings.TrimSpace(j.Group)!=j.Group||len(j.Group)>128||len(j.Grades)>10000{return errors.New("invalid split")}
  p,e:=search.Parse(j.Query);if e!=nil||p.Site!=j.Site{return errors.New("invalid judged query")}
  raw,_:=json.Marshal(p);key:=string(raw);if queries[key]{return errors.New("duplicate query")};queries[key]=true
  if prior,ok:=groups[j.Group];ok&&prior!=j.Split{return errors.New("holdout group leakage")};groups[j.Group]=j.Split
  positive:=false;for id,g:=range j.Grades{if id<=0||g<0||g>3{return errors.New("invalid grade")};positive=positive||g>0};if !positive{return errors.New("no positive judgment")}
  if j.Split=="development"{
   if fitted{return errors.New("development after holdout")}
   examples,e:=search.LinearPairs(j.Query,j.Pool,j.Grades);if e!=nil{return e}
   if len(examples)==0{return errors.New("development query has no graded pair")}
   if len(examples)>32{examples=examples[:32]};if len(pairs)+len(examples)>64000{return errors.New("training pair limit")}
   pairs=append(pairs,examples...);development++;return nil
  }
  if !fitted{model,e=search.TrainLinear(pairs);if e!=nil{return e};fitted=true}
  a,b,e:=search.CompareLinearPool(j.Query,j.Pool,model);if e!=nil{return e}
  addQuality(&test,a,b,j.Grades);return nil
 });if e!=nil{return e}
 if !fitted||test.Queries==0{return errors.New("development and independent holdout required")}
 summary:=test.average()
 review:=development>=1200&&test.Queries>=300&&summary.CandidateNDCG>=summary.BaselineNDCG+.005&&summary.CandidateRecall>=summary.BaselineRecall-.002&&float64(test.Regressed)/float64(test.Queries)<=.20
 report:=map[string]any{"algorithm":"aionet-ltr-v1","development_queries":development,"training_pairs":len(pairs),"holdout":summary,"model":model,"eligible_for_operator_review":review,"production_approved":false,"fixed_pool":true}
 return json.NewEncoder(os.Stdout).Encode(report)
}
