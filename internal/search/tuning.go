package search

import("context";"database/sql";"math";"net/url";"strings";"sync/atomic";"time")

type Tuning struct{Title,URL,Snippet,Intent float64}
func DefaultTuning()Tuning{return Tuning{4,1.5,.4,3}}
func(t Tuning)Valid()bool{for _,v:=range []float64{t.Title,t.URL,t.Snippet,t.Intent}{if math.IsNaN(v)||math.IsInf(v,0)||v<0||v>10{return false}};return true}
type TuningCache struct{value atomic.Pointer[Tuning]}
func(c *TuningCache)Get()Tuning{if t:=c.value.Load();t!=nil{return *t};return DefaultTuning()}
func(e *Engine)SetTuning(c *TuningCache){e.tuning=c}
func(c *TuningCache)Run(ctx context.Context,db *sql.DB)error{
 tick:=time.NewTicker(15*time.Second);defer tick.Stop()
 for{child,cancel:=context.WithTimeout(ctx,2*time.Second);var t Tuning
 err:=db.QueryRowContext(child,"SELECT title_weight,url_weight,snippet_weight,intent_weight FROM corpus.ranking_settings WHERE singleton").Scan(&t.Title,&t.URL,&t.Snippet,&t.Intent);cancel()
 if err==nil&&t.Valid(){c.value.Store(&t)}
 select{case <-ctx.Done():return nil;case <-tick.C:}
 }
}
func purchaseEvidence(p Plan,h Hit)float64{
 // Evaluate each independently valid branch; an alias OR must not remove
 // commercial intent, and matching half of two branches is not evidence.
 for _,branch:=range p.Branches{if branchPurchaseEvidence(branch,h)>0{return 1}}
 return 0
}
func branchPurchaseEvidence(branch []Term,h Hit)float64{
 intent:=false;entity:=map[string]bool{}
 for _,t:=range branch{for _,w:=range strings.Fields(t.Text){switch{case intentWord(w):intent=true;case queryNoise[w]||queryRegion(Plan{Branches:[][]Term{{{Text:w}}}})!="":continue;default:entity[w]=true}}}
 if !intent||len(entity)==0{return 0}
 path:="";if u,e:=url.Parse(h.URL);e==nil{path=u.Path}
 title:=rankTokens(h.Title);route:=rankTokens(path)
 // Commercial intent is useful only when the requested entity is present.
 if presentationCoverage(entity,append(append([]string{},title...),route...))<.8{return 0}
 for w:=range entity{found:=false;for _,v:=range append(append([]string{},title...),route...){if topicMatch(w,v){found=true;break}};if !found{return 0}}
 score:=0.0
 for _,w:=range append(append([]string{},title...),route...){switch w{case "купить","продажа","цена","цену","стоимость","sale","buy","price","catalog","cars","auto","avto","наличии","дилер":score=1}}
 if score==0{return 0}
 return score
}
