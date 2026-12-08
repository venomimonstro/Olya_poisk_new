package sourceadmin

import (
 "context"
 "strings"
 "time"
)
type Review struct{ID int64;Origin string;RequestedAt time.Time;Verified bool}
func(s Store) PendingReviews(ctx context.Context,after int64,limit int)([]Review,error){
 if s.DB==nil||after<0||limit<1||limit>100{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,origin,requested_at,verified FROM workspace.pending_source_reviews($1,$2)",after,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Review,0,limit)
 for rows.Next(){
  var r Review
  if e=rows.Scan(&r.ID,&r.Origin,&r.RequestedAt,&r.Verified);e!=nil{return nil,e}
  if r.ID<=after||len(out)>=limit{return nil,ErrInvalid}
  out=append(out,r);after=r.ID
 }
 return out,rows.Err()
}
func(s Store) DecideReview(ctx context.Context,id int64,decision,note string)(string,error){
 if s.DB==nil||id<1||(decision!="accepted"&&decision!="rejected")||!validReason(note)||len(note)>512{return "",ErrInvalid}
 var result string
 e:=s.DB.QueryRowContext(ctx,"SELECT workspace.decide_source_review($1,$2,$3)",id,decision,strings.TrimSpace(note)).Scan(&result)
 if e!=nil{return "",e};switch result{case "accepted","rejected","expired":return result,nil};return "",ErrInvalid
}
