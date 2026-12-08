package business

import(
 "context"
 "database/sql"
 "strings"
 "time"
)

type Operator struct{DB *sql.DB}
type SourceInfo struct{ID int64;Label,RightsReference string;Approved bool;ApprovedUntil time.Time}
func(o Operator) Sources(ctx context.Context,after int64,limit int)([]SourceInfo,error){
 if o.DB==nil||after<0||limit<1||limit>100{return nil,ErrInvalid}
 rows,e:=o.DB.QueryContext(ctx,"SELECT id,label,rights_reference,approved AND approved_until>clock_timestamp(),approved_until FROM business.sources WHERE id>$1 ORDER BY id LIMIT $2",after,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]SourceInfo,0,limit)
 for rows.Next(){var r SourceInfo;if e=rows.Scan(&r.ID,&r.Label,&r.RightsReference,&r.Approved,&r.ApprovedUntil);e!=nil{return nil,e};out=append(out,r)}
 return out,rows.Err()
}
func(o Operator) Register(ctx context.Context,label,rights string)(int64,error){
 if o.DB==nil||!textOK(label,160,true)||!textOK(rights,1024,true){return 0,ErrInvalid}
 var id int64;e:=o.DB.QueryRowContext(ctx,"SELECT business.register_source($1,$2)",strings.TrimSpace(label),strings.TrimSpace(rights)).Scan(&id);return id,e
}
func(o Operator) Review(ctx context.Context,id int64,approve bool,days int,reason string)error{
 if o.DB==nil||id<1||!textOK(reason,1024,true)||approve&&(days<1||days>365)||!approve&&days!=0{return ErrInvalid}
 _,e:=o.DB.ExecContext(ctx,"SELECT business.review_source($1,$2,$3,$4)",id,approve,days,strings.TrimSpace(reason));return e
}
func(o Operator) Hide(ctx context.Context,source,branch int64,reason string)error{
 if o.DB==nil||source<1||branch<1||!textOK(reason,1024,true){return ErrInvalid}
 _,e:=o.DB.ExecContext(ctx,"SELECT business.hide_branch($1,$2,$3)",source,branch,strings.TrimSpace(reason));return e
}
