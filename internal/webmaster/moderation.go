package webmaster

import (
 "context"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type PropertyReview struct {
 PropertyID, SourceState, Decision, Note string
 ID *int64
 RequestedAt, DecidedAt *time.Time
}
func(r PropertyReview) SourceLabel()string{
 switch r.SourceState{case "approved":return "Источник допущен к обходу";case "blocked":return "Источник не допущен";default:return "Источник не зарегистрирован"}
}
func(r PropertyReview) DecisionLabel()string{
 switch r.Decision{case "pending":return "Ожидает модерации";case "accepted":return "Заявка рассмотрена";case "rejected":return "Заявка отклонена";case "expired":return "Подтверждение истекло";default:return "Заявка не подавалась"}
}
func(s Store) RequestSourceReview(ctx context.Context,session,project,property string)(string,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return "",ErrProof}
 var status string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.request_source_review($1,$2::uuid,$3::uuid)",digest[:],project,property).Scan(&status)
 if e!=nil{return "",e}
 switch status{case "queued","pending","already_approved","cooldown","capacity":return status,nil};return "",ErrProof
}
func(s Store) PropertyReviews(ctx context.Context,session,project string)(map[string]PropertyReview,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT property_id::text,source_state,review_id,decision,requested_at,decided_at,note FROM workspace.property_reviews($1,$2::uuid)",digest[:],project)
 if e!=nil{return nil,e};defer rows.Close()
 out:=map[string]PropertyReview{}
 for rows.Next(){
  var r PropertyReview
  if e=rows.Scan(&r.PropertyID,&r.SourceState,&r.ID,&r.Decision,&r.RequestedAt,&r.DecidedAt,&r.Note);e!=nil{return nil,e}
  if len(out)>=20||!uuidPattern.MatchString(r.PropertyID)||len(r.Note)>512{return nil,ErrProof}
  if _,ok:=out[r.PropertyID];ok{return nil,ErrProof}
  switch r.SourceState{case "unknown","approved","blocked":default:return nil,ErrProof}
  switch r.Decision{
   case "none":if r.ID!=nil||r.RequestedAt!=nil||r.DecidedAt!=nil{return nil,ErrProof}
   case "pending":if r.ID==nil||*r.ID<=0||r.RequestedAt==nil||r.DecidedAt!=nil{return nil,ErrProof}
   case "accepted","rejected","expired":if r.ID==nil||*r.ID<=0||r.RequestedAt==nil||r.DecidedAt==nil{return nil,ErrProof}
   default:return nil,ErrProof
  }
  out[r.PropertyID]=r
 }
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
type Backlink struct{Origin string;Pages int64;Partial bool}
func(s Store) Backlinks(ctx context.Context,session,project,property string)([]Backlink,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT origin,observed_pages,partial FROM workspace.backlink_report($1,$2::uuid,$3::uuid)",digest[:],project,property)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Backlink,0,50);seen:=map[string]bool{}
 for rows.Next(){
  var r Backlink
  if e=rows.Scan(&r.Origin,&r.Pages,&r.Partial);e!=nil{return nil,e}
  if len(out)>=50||r.Pages<1||r.Pages>1001||seen[r.Origin]||len(r.Origin)>512{return nil,ErrProof}
  seen[r.Origin]=true;out=append(out,r)
 }
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
