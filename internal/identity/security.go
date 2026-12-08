package identity

import (
 "context"
 "database/sql"
 "errors"
 "regexp"
 "time"
)
var publicID=regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
type SessionView struct{ID string;Created,Seen,Expires time.Time;Current bool}
type SecurityEvent struct{Action string;At time.Time}
type SecurityView struct{Email string;Sessions []SessionView;Events []SecurityEvent}
// SecurityOverview never returns a bearer token or a session digest.
func(s Store) SecurityOverview(ctx context.Context,token string)(SecurityView,error){
 var v SecurityView
 d,e:=SessionDigest(token);if e!=nil||s.DB==nil{return v,ErrDenied}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return v,e};defer tx.Rollback()
 account,e:=securityActor(ctx,tx,d);if e!=nil{return v,e}
 if e=tx.QueryRowContext(ctx,"SELECT email FROM identity.accounts WHERE id=$1::uuid",account).Scan(&v.Email);e!=nil{return v,e}
 rows,e:=tx.QueryContext(ctx,`SELECT public_id::text,created_at,last_seen_at,expires_at,digest=$2 FROM identity.sessions WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>clock_timestamp() AND last_seen_at>clock_timestamp()-interval '2 hours' ORDER BY created_at DESC LIMIT 10`,account,d[:]);if e!=nil{return v,e}
 for rows.Next(){var x SessionView;if e=rows.Scan(&x.ID,&x.Created,&x.Seen,&x.Expires,&x.Current);e!=nil{rows.Close();return SecurityView{},e};if !publicID.MatchString(x.ID){rows.Close();return SecurityView{},ErrDenied};v.Sessions=append(v.Sessions,x)}
 e=rows.Err();rows.Close();if e!=nil{return SecurityView{},e}
 rows,e=tx.QueryContext(ctx,"SELECT action,recorded_at FROM identity.security_events WHERE account_id=$1::uuid ORDER BY id DESC LIMIT 30",account);if e!=nil{return SecurityView{},e}
 for rows.Next(){var x SecurityEvent;if e=rows.Scan(&x.Action,&x.At);e!=nil{rows.Close();return SecurityView{},e};v.Events=append(v.Events,x)}
 e=rows.Err();rows.Close();if e!=nil{return SecurityView{},e}
 if e=tx.Commit();e!=nil{return SecurityView{},e};return v,nil
}
func securityActor(ctx context.Context,tx *sql.Tx,d [32]byte)(string,error){
 var account string
 e:=tx.QueryRowContext(ctx,"SELECT account_id::text FROM identity.sessions WHERE digest=$1",d[:]).Scan(&account)
 if errors.Is(e,sql.ErrNoRows){return "",ErrDenied};if e!=nil{return "",e}
 e=tx.QueryRowContext(ctx,"SELECT id::text FROM identity.accounts WHERE id=$1::uuid AND disabled_at IS NULL AND verified_at IS NOT NULL FOR UPDATE",account).Scan(&account)
 if errors.Is(e,sql.ErrNoRows){return "",ErrDenied};if e!=nil{return "",e}
 var actual string
 e=tx.QueryRowContext(ctx,`UPDATE identity.sessions SET last_seen_at=clock_timestamp() WHERE digest=$1 AND account_id=$2::uuid AND revoked_at IS NULL AND expires_at>clock_timestamp() AND last_seen_at>clock_timestamp()-interval '2 hours' RETURNING account_id::text`,d[:],account).Scan(&actual)
 if errors.Is(e,sql.ErrNoRows){return "",ErrDenied};if e!=nil{return "",e};return actual,nil
}
// RevokeSessions revokes only sessions of the authenticated account.
// "others" preserves the current session; a public UUID cannot log in.
func(s Store) RevokeSessions(ctx context.Context,token,target string)(bool,error){
 d,e:=SessionDigest(token);if e!=nil||s.DB==nil||target!="others"&&!publicID.MatchString(target){return false,ErrDenied}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return false,e};defer tx.Rollback()
 actor,e:=securityActor(ctx,tx,d);if e!=nil{return false,e}
 current:=false
 if target=="others"{
  _,e=tx.ExecContext(ctx,"UPDATE identity.sessions SET revoked_at=clock_timestamp() WHERE account_id=$1::uuid AND digest<>$2 AND revoked_at IS NULL",actor,d[:])
 }else{
  e=tx.QueryRowContext(ctx,"UPDATE identity.sessions SET revoked_at=clock_timestamp() WHERE account_id=$1::uuid AND public_id=$2::uuid AND revoked_at IS NULL RETURNING digest=$3",actor,target,d[:]).Scan(&current)
  if errors.Is(e,sql.ErrNoRows){return false,ErrDenied}
 }
 if e!=nil{return false,e};if e=tx.Commit();e!=nil{return false,e};return current,nil
}
