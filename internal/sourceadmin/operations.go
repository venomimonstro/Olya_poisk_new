package sourceadmin

import (
 "context"
 "database/sql"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxImportOrigins=10000
const MaxImportBytes=256<<10
type Imported struct{Origin string;ID int64;Created bool}
// ParseImport validates the entire batch before it can reach the database.
func ParseImport(raw string)([]string,error){
 if len(raw)>MaxImportBytes{return nil,ErrInvalid}
 out:=make([]string,0,100);seen:=map[string]bool{}
 for _,line:=range strings.Split(raw,"\n"){
  line=strings.TrimSpace(line);if line==""{continue}
  if !strings.Contains(line,"://"){line="https://"+line}
  n,e:=NormalizeOrigin(line);if e!=nil{return nil,e}
  if seen[n]{continue};if len(out)>=MaxImportOrigins{return nil,ErrInvalid};seen[n]=true;out=append(out,n)
 }
 if len(out)==0{return nil,ErrInvalid};return out,nil
}
func(s Store) Import(ctx context.Context,raw,reason string)([]Imported,error){
 origins,e:=ParseImport(raw);if e!=nil||s.DB==nil||!validReason(reason){return nil,ErrInvalid}
 // pgx stdlib supports typed slices as PostgreSQL array parameters.
 rows,e:=s.DB.QueryContext(ctx,"SELECT origin,id,created FROM crawl.import_sources($1::text[],$2)",origins,strings.TrimSpace(reason));if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Imported,0,len(origins))
 for rows.Next(){var x Imported;if e=rows.Scan(&x.Origin,&x.ID,&x.Created);e!=nil{return nil,e};if len(out)>=len(origins)||x.ID<1||x.Origin!=origins[len(out)]{return nil,ErrInvalid};out=append(out,x)}
 if e=rows.Err();e!=nil{return nil,e};if len(out)!=len(origins){return nil,ErrInvalid};return out,nil
}
type QueueItem struct{State,Kind string;Count int64;Earliest time.Time}
func(s Store) Queue(ctx context.Context,id int64)([]QueueItem,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT state,kind,items,earliest FROM crawl.source_queue($1)",id);if e!=nil{return nil,e};defer rows.Close()
 out:=make([]QueueItem,0,10)
 for rows.Next(){var x QueueItem;if e=rows.Scan(&x.State,&x.Kind,&x.Count,&x.Earliest);e!=nil{return nil,e};if len(out)>=10||x.Count<1{return nil,ErrInvalid};out=append(out,x)}
 return out,rows.Err()
}
type AuditItem struct{ID int64;Action,Reason,Actor string;Before *int64;After int64;At time.Time}
func(s Store) Audit(ctx context.Context,id int64)([]AuditItem,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,action,reason,actor,before_version,after_version,created_at FROM crawl.source_audit WHERE origin_id=$1 ORDER BY id DESC LIMIT 50",id);if e!=nil{return nil,e};defer rows.Close()
 out:=make([]AuditItem,0,50)
 for rows.Next(){var a AuditItem;var prior sql.NullInt64;if e=rows.Scan(&a.ID,&a.Action,&a.Reason,&a.Actor,&prior,&a.After,&a.At);e!=nil{return nil,e};if prior.Valid{a.Before=&prior.Int64};out=append(out,a)}
 return out,rows.Err()
}
type SeedAudit struct{ID,JobID int64;Kind,Reason,Actor string;At time.Time}
func(s Store) Seeds(ctx context.Context,id int64)([]SeedAudit,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,job_id,kind,reason,actor,recorded_at FROM crawl.seed_audit WHERE origin_id=$1 ORDER BY id DESC LIMIT 50",id);if e!=nil{return nil,e};defer rows.Close()
 out:=make([]SeedAudit,0,50)
 for rows.Next(){var a SeedAudit;if e=rows.Scan(&a.ID,&a.JobID,&a.Kind,&a.Reason,&a.Actor,&a.At);e!=nil{return nil,e};out=append(out,a)}
 return out,rows.Err()
}
func(s Store) Seed(ctx context.Context,id,version int64,raw,kind,reason string)(string,error){
 if s.DB==nil||id<1||version<1||len(raw)>1024||(kind!="page"&&kind!="sitemap")||!validReason(reason){return "",ErrInvalid}
 n,e:=registry.Normalize(raw);if e!=nil||n!=raw{return "",ErrInvalid}
 var state string
 e=s.DB.QueryRowContext(ctx,"SELECT crawl.seed_source($1,$2,$3,$4,$5)",id,version,n,kind,strings.TrimSpace(reason)).Scan(&state)
 if e!=nil{return "",e};switch state{case "queued","already_known","not_eligible","capacity":return state,nil};return "",ErrInvalid
}
