package identity

import (
 "context"
 "crypto/hmac"
 "database/sql"
 "errors"
)

type Store struct{DB *sql.DB;Key []byte}
type Mailer interface{SendCode(context.Context,string,string)error}
type Session struct{AccountID,Token string}

// Request reserves both global and address-specific sending budgets before
// delivery. Every new issue consumes the previous challenge. No retry on
// ambiguous delivery. The caller must additionally enforce edge IP limits.
func(s Store) Request(ctx context.Context,email string,m Mailer)(string,error){
 email,e:=NormalizeEmail(email);if e!=nil||s.DB==nil||m==nil{return "",ErrDenied}
 id,e:=RandomID();if e!=nil{return "",e}
 code,e:=NewCode();if e!=nil{return "",e}
 digest,e:=CodeDigest(s.Key,id,email,code);if e!=nil{return "",e}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return "",e};defer tx.Rollback()
 var day,today string;var used,limit int
 if e=tx.QueryRowContext(ctx,"SELECT to_char(budget_day,'YYYY-MM-DD'),used,daily_limit FROM identity.login_budget WHERE singleton FOR UPDATE").Scan(&day,&used,&limit);e!=nil{return "",e}
 if e=tx.QueryRowContext(ctx,"SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD')").Scan(&today);e!=nil{return "",e}
 if today<day{return "",ErrRate}
 if today>day{used=0}
 if used>=limit{return "",ErrRate}
 var updated string
 // Global row serializes all issue attempts, including first use of an address.
 e=tx.QueryRowContext(ctx,`INSERT INTO identity.login_addresses(email,last_issued_at,budget_day,issued)
 VALUES($1,clock_timestamp(),$2::date,1)
 ON CONFLICT(email) DO UPDATE SET last_issued_at=excluded.last_issued_at,budget_day=excluded.budget_day,
 issued=CASE WHEN identity.login_addresses.budget_day<excluded.budget_day THEN 1 ELSE identity.login_addresses.issued+1 END
 WHERE identity.login_addresses.last_issued_at<=clock_timestamp()-interval '60 seconds'
 AND identity.login_addresses.budget_day<=excluded.budget_day
 AND (identity.login_addresses.budget_day<excluded.budget_day OR identity.login_addresses.issued<5)
 RETURNING email`,email,today).Scan(&updated)
 if errors.Is(e,sql.ErrNoRows){return "",ErrRate};if e!=nil{return "",e}
 if _,e=tx.ExecContext(ctx,"UPDATE identity.login_challenges SET consumed_at=clock_timestamp() WHERE email=$1 AND consumed_at IS NULL",email);e!=nil{return "",e}
 if _,e=tx.ExecContext(ctx,"INSERT INTO identity.login_challenges(id,email,digest,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '5 minutes')",id,email,digest[:]);e!=nil{return "",e}
 if _,e=tx.ExecContext(ctx,"UPDATE identity.login_budget SET budget_day=$1::date,used=$2 WHERE singleton",today,used+1);e!=nil{return "",e}
 if e=tx.Commit();e!=nil{return "",e}
 if e=m.SendCode(ctx,email,code);e!=nil{
  // Ambiguous delivery never grants a session. Do not refund or resend.
  // Leave the code usable only if the recipient actually received it;
  // the caller gets a generic failure and the same issue cooldown applies.
  return "",errors.New("email delivery unavailable")
 }
 return id,nil
}

func(s Store) Verify(ctx context.Context,id,code string)(Session,error){
 if s.DB==nil||len(s.Key)!=32||!noncePattern.MatchString(id)||!codePattern.MatchString(code){return Session{},ErrDenied}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return Session{},e};defer tx.Rollback()
 var email string;var want []byte;var attempts int
 e=tx.QueryRowContext(ctx,`SELECT email,digest,attempts FROM identity.login_challenges
 WHERE id=$1 AND consumed_at IS NULL AND expires_at>clock_timestamp() AND attempts<5 FOR UPDATE`,id).Scan(&email,&want,&attempts)
 if errors.Is(e,sql.ErrNoRows){return Session{},ErrDenied};if e!=nil{return Session{},e}
 got,e:=CodeDigest(s.Key,id,email,code);if e!=nil{return Session{},e}
 if !hmac.Equal(want,got[:]){
  if _,e=tx.ExecContext(ctx,"UPDATE identity.login_challenges SET attempts=attempts+1 WHERE id=$1",id);e!=nil{return Session{},e}
  if e=tx.Commit();e!=nil{return Session{},e};return Session{},ErrDenied
 }
 account,e:=RandomUUID();if e!=nil{return Session{},e}
 if _,e=tx.ExecContext(ctx,`INSERT INTO identity.accounts(id,email,verified_at)
 VALUES($1::uuid,$2,clock_timestamp()) ON CONFLICT(email) DO NOTHING`,account,email);e!=nil{return Session{},e}
 var disabled bool
 if e=tx.QueryRowContext(ctx,"SELECT id::text,disabled_at IS NOT NULL FROM identity.accounts WHERE email=$1 FOR UPDATE",email).Scan(&account,&disabled);e!=nil{return Session{},e}
 var consumed string
 if e=tx.QueryRowContext(ctx,"UPDATE identity.login_challenges SET consumed_at=clock_timestamp() WHERE id=$1 AND consumed_at IS NULL AND expires_at>clock_timestamp() RETURNING id",id).Scan(&consumed);errors.Is(e,sql.ErrNoRows){return Session{},ErrDenied}else if e!=nil{return Session{},e}
 if disabled{if e=tx.Commit();e!=nil{return Session{},e};return Session{},ErrDenied}
 if _,e=tx.ExecContext(ctx,"UPDATE identity.accounts SET verified_at=coalesce(verified_at,clock_timestamp()) WHERE id=$1::uuid",account);e!=nil{return Session{},e}
 token,digest,e:=NewSession();if e!=nil{return Session{},e}
 // Bound simultaneously usable sessions per account. Keep recent nine,
 // then add this one; account lock serializes competing successful logins.
 if _,e=tx.ExecContext(ctx,`UPDATE identity.sessions SET revoked_at=clock_timestamp()
 WHERE digest IN (SELECT digest FROM identity.sessions WHERE account_id=$1::uuid AND revoked_at IS NULL
 AND expires_at>clock_timestamp() ORDER BY created_at DESC,digest OFFSET 9)`,account);e!=nil{return Session{},e}
 if _,e=tx.ExecContext(ctx,"INSERT INTO identity.sessions(digest,account_id,expires_at) VALUES($1,$2::uuid,clock_timestamp()+interval '24 hours')",digest[:],account);e!=nil{return Session{},e}
 if e=tx.Commit();e!=nil{return Session{},e};return Session{account,token},nil
}

// Authenticate derives identity only from the opaque cookie and live DB
// state. Absolute lifetime 24h, idle lifetime 2h, no refresh past expiry.
func(s Store) Authenticate(ctx context.Context,token string)(string,error){
 if s.DB==nil{return "",ErrDenied}
 digest,e:=SessionDigest(token);if e!=nil{return "",e}
 var account string
 e=s.DB.QueryRowContext(ctx,`UPDATE identity.sessions s SET last_seen_at=clock_timestamp()
 FROM identity.accounts a WHERE s.digest=$1 AND s.account_id=a.id AND s.revoked_at IS NULL
 AND s.expires_at>clock_timestamp() AND s.last_seen_at>clock_timestamp()-interval '2 hours'
 AND a.disabled_at IS NULL AND a.verified_at IS NOT NULL RETURNING s.account_id::text`,digest[:]).Scan(&account)
 if errors.Is(e,sql.ErrNoRows){return "",ErrDenied};return account,e
}
func(s Store) Logout(ctx context.Context,token string)error{
 if s.DB==nil{return ErrDenied}
 digest,e:=SessionDigest(token);if e!=nil{return e}
 _,e=s.DB.ExecContext(ctx,"UPDATE identity.sessions SET revoked_at=clock_timestamp() WHERE digest=$1 AND revoked_at IS NULL",digest[:]);return e
}
