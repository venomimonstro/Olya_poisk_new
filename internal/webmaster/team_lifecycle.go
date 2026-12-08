package webmaster
import("context";"database/sql";"errors";"time";"github.com/venomimonstro/Olya_poisk_new/internal/identity")
type PendingInvite struct{Email,Role string;Expires time.Time}
type Transfer struct{Member string;Expires time.Time;CanAccept bool}
type TeamEvent struct{Action,Actor string;Subject,Role *string;At time.Time}
func(s Store) TeamLifecycle(ctx context.Context,session,project string)([]PendingInvite,[]TeamEvent,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT email,role,expires_at FROM workspace.pending_invites($1,$2::uuid)",d[:],project);if e!=nil{return nil,nil,e}
 var invites []PendingInvite;for rows.Next(){var i PendingInvite;if e=rows.Scan(&i.Email,&i.Role,&i.Expires);e!=nil||len(invites)>=100||!validTeamRole(i.Role){rows.Close();return nil,nil,ErrProof};invites=append(invites,i)};e=rows.Err();rows.Close();if e!=nil{return nil,nil,e}
 rows,e=s.DB.QueryContext(ctx,"SELECT action,actor::text,subject::text,role,recorded_at FROM workspace.team_events($1,$2::uuid)",d[:],project);if e!=nil{return nil,nil,e};defer rows.Close()
 var events []TeamEvent;for rows.Next(){var a TeamEvent;if e=rows.Scan(&a.Action,&a.Actor,&a.Subject,&a.Role,&a.At);e!=nil||len(events)>=50||!uuidPattern.MatchString(a.Actor){return nil,nil,ErrProof};events=append(events,a)}
 return invites,events,rows.Err()
}
func(s Store) TransferStatus(ctx context.Context,session,project string)(*Transfer,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,ErrProof}
 var t Transfer;e=s.DB.QueryRowContext(ctx,"SELECT member_id::text,expires_at,can_accept FROM workspace.transfer_status($1,$2::uuid)",d[:],project).Scan(&t.Member,&t.Expires,&t.CanAccept)
 if errors.Is(e,sql.ErrNoRows){return nil,nil};if e!=nil{return nil,e};if !uuidPattern.MatchString(t.Member)||t.Expires.IsZero(){return nil,ErrProof};return &t,nil
}
func(s Store) TeamAction(ctx context.Context,session,project,action,target string)error{
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return ErrProof}
 switch action{
 case "cancel-invite":
  email,e:=identity.NormalizeEmail(target);if e!=nil{return ErrProof};_,e=s.DB.ExecContext(ctx,"SELECT workspace.cancel_invite($1,$2::uuid,$3)",d[:],project,email);return e
 case "offer-transfer":
  if !uuidPattern.MatchString(target){return ErrProof};_,e=s.DB.ExecContext(ctx,"SELECT workspace.offer_transfer($1,$2::uuid,$3::uuid)",d[:],project,target);return e
 case "cancel-transfer":
  if target!=""{return ErrProof};_,e=s.DB.ExecContext(ctx,"SELECT workspace.cancel_transfer($1,$2::uuid)",d[:],project);return e
 case "accept-transfer":
  if target!=""{return ErrProof};_,e=s.DB.ExecContext(ctx,"SELECT workspace.accept_transfer($1,$2::uuid)",d[:],project);return e
 default:return ErrProof
 }
}
