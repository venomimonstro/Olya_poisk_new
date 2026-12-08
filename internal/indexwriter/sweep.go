package indexwriter

import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
)

// EnginePage uses immutable numeric IDs, not OFFSET or relevance.
// All hits must be ordered and within the requested range.
func(m *Manticore) EnginePage(ctx context.Context,after int64,limit int)([]int64,error){
 if after<0||limit<1||limit>50{return nil,errors.New("invalid engine cursor")}
 var res struct{
  Error,Warning json.RawMessage
  TimedOut bool `json:"timed_out"`
  Hits *struct{Rows []struct{ID int64 `json:"_id"`} `json:"hits"`} `json:"hits"`
 }
 q:=map[string]any{"table":"oly_web","query":map[string]any{"range":map[string]any{"id":map[string]int64{"gt":after}}},"sort":[]any{map[string]string{"id":"asc"}},"limit":limit,"_source":false,"options":map[string]int{"max_query_time":500,"max_matches":1000}}
 if e:=m.request(ctx,"/search",q,&res);e!=nil{return nil,e}
 if bad(res.Error)||bad(res.Warning)||res.TimedOut||res.Hits==nil||res.Hits.Rows==nil||len(res.Hits.Rows)>limit{return nil,errors.New("incomplete engine page")}
 out:=make([]int64,0,len(res.Hits.Rows));last:=after
 for _,r:=range res.Hits.Rows{if r.ID<=last{return nil,errors.New("unordered engine page")};out=append(out,r.ID);last=r.ID}
 return out,nil
}
type SweepSource interface{Disposition(context.Context,int64)(string,error)}
type SweepIndex interface{
 EnginePage(context.Context,int64,int)([]int64,error)
 DeleteVerified(context.Context,int64)error
}
type SweepResult struct{
 LastRevision int64 `json:"last_revision"`
 Checked,Kept,Orphan,Obsolete,Fenced,Removed,Changed int
}
func removable(s string)bool{return s=="orphan"||s=="obsolete"||s=="fenced"}
// Any outbox record, not only an active lease, protects the revision.
// A latest or published revision with matching current policy is preserved.
func(p ReconcilePostgres) Disposition(ctx context.Context,id int64)(string,error){
 if p.DB==nil||id<1{return "",errors.New("invalid disposition request")}
 var state string
 e:=p.DB.QueryRowContext(ctx,`SELECT CASE
 WHEN EXISTS(SELECT 1 FROM corpus.index_outbox q WHERE q.revision_id=r.id) THEN 'keep'
 WHEN r.policy_version<>d.policy_version OR r.origin_policy_version<>o.policy_version THEN 'fenced'
 WHEN d.latest_revision_id>r.id AND d.published_revision_id IS DISTINCT FROM r.id THEN 'obsolete'
 ELSE 'keep' END
 FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id JOIN crawl.origins o ON o.id=d.origin_id WHERE r.id=$1`,id).Scan(&state)
 if errors.Is(e,sql.ErrNoRows){return "orphan",nil};return state,e
}
// Apply requires all mutators stopped, same corpus identity and a reviewed
// backup. Default audit never deletes or rewrites anything.
func SweepPage(ctx context.Context,s SweepSource,i SweepIndex,after int64,limit int,apply bool)(SweepResult,error){
 out:=SweepResult{LastRevision:after}
 if s==nil||i==nil||after<0||limit<1||limit>50{return out,errors.New("invalid sweep configuration")}
 ids,e:=i.EnginePage(ctx,after,limit);if e!=nil{return out,e}
 if len(ids)>limit{return out,errors.New("oversized engine page")}
 last:=after
 for _,id:=range ids{if id<=last{return out,errors.New("invalid engine cursor")};last=id}
 for _,id:=range ids{
  if e=ctx.Err();e!=nil{return out,e}
  state,e:=s.Disposition(ctx,id);if e!=nil{return out,e}
  if state!="keep"&&!removable(state){return out,errors.New("invalid disposition")}
  changed,removed:=false,false
  if apply&&removable(state){
   again,e:=s.Disposition(ctx,id);if e!=nil{return out,e}
   if again!=state{changed=true}else{if e=i.DeleteVerified(ctx,id);e!=nil{return out,e};removed=true}
  }
  switch state{case "keep":out.Kept++;case "orphan":out.Orphan++;case "obsolete":out.Obsolete++;case "fenced":out.Fenced++}
  if changed{out.Changed++};if removed{out.Removed++}
  out.Checked++;out.LastRevision=id
 }
 return out,nil
}
