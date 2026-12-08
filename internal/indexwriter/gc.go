package indexwriter

import(
 "context"
 "database/sql"
 "errors"
)
type GCPostgres struct{DB *sql.DB}
type GCSource interface{
 Candidates(context.Context,int64,int)([]int64,error)
 Collect(context.Context,int64)(bool,bool,error)
}
type GCIndex interface{
 Inspect(context.Context,int64)(IndexState,error)
 DeleteVerified(context.Context,int64)error
}
type GCResult struct{
 LastRevision int64 `json:"last_revision"`
 Checked,IndexPresent,IndexRemoved,RevisionsRemoved,ContentsRemoved,Changed int
}
func(p GCPostgres) Candidates(ctx context.Context,after int64,limit int)([]int64,error){
 if p.DB==nil||after<0||limit<1||limit>50{return nil,errors.New("invalid GC page")}
 rows,e:=p.DB.QueryContext(ctx,"SELECT revision_id FROM corpus.gc_candidates($1,$2)",after,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]int64,0,limit)
 for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};if len(out)>=limit{return nil,errors.New("oversized GC page")};out=append(out,id)}
 return out,rows.Err()
}
func(p GCPostgres) Collect(ctx context.Context,id int64)(bool,bool,error){
 if p.DB==nil||id<1{return false,false,errors.New("invalid GC revision")}
 var rev,body bool
 e:=p.DB.QueryRowContext(ctx,"SELECT revision_removed,content_removed FROM corpus.gc_revision($1)",id).Scan(&rev,&body);return rev,body,e
}
// Never remove authoritative history until its exact index ID is proven
// absent. Database collection revalidates age, references and policy scope
// in a separate transaction; no network calls inside the SQL transaction.
// All mutators must be stopped for the duration of apply.
func GCPage(ctx context.Context,s GCSource,i GCIndex,after int64,limit int,apply bool)(GCResult,error){
 out:=GCResult{LastRevision:after}
 if s==nil||i==nil||after<0||limit<1||limit>50{return out,errors.New("invalid GC configuration")}
 ids,e:=s.Candidates(ctx,after,limit);if e!=nil{return out,e};if len(ids)>limit{return out,errors.New("oversized GC page")}
 last:=after;for _,id:=range ids{if id<=last{return out,errors.New("invalid GC cursor")};last=id}
 for _,id:=range ids{
  if e=ctx.Err();e!=nil{return out,e}
  state,e:=i.Inspect(ctx,id);if e!=nil{return out,e}
  removed,rev,body:=false,false,false
  if apply{
   // Recheck before any destructive engine operation, in addition to
   // the SQL-side check after verified absence.
   current,err:=s.Candidates(ctx,id-1,1);if err!=nil{return out,err}
   if len(current)>1||len(current)==1&&current[0]<id{return out,errors.New("invalid GC recheck")}
   if len(current)==0||current[0]!=id{out.Changed++;out.Checked++;out.LastRevision=id;continue}
   // The engine may already have been cleaned by a previous interrupted run.
   if state.Found{if e=i.DeleteVerified(ctx,id);e!=nil{return out,e};removed=true}
   rev,body,e=s.Collect(ctx,id);if e!=nil{return out,e}
   if body&&!rev{return out,errors.New("invalid GC outcome")}
  }
  if state.Found{out.IndexPresent++};if removed{out.IndexRemoved++}
  if rev{out.RevisionsRemoved++};if body{out.ContentsRemoved++}
  if apply&&!rev{out.Changed++};out.Checked++;out.LastRevision=id
 }
 return out,nil
}
