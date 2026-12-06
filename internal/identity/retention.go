package identity

import("context";"database/sql";"errors")

// Prune belongs to a separate maintenance identity. Never deletes accounts,
// live credentials or current-day rate-limit records.
type Pruner struct{DB *sql.DB}
func(p Pruner) Step(ctx context.Context)(bool,error){
 if p.DB==nil{return false,errors.New("identity retention unavailable")}
 queries:=[]string{
  `WITH expired AS (SELECT id FROM identity.login_challenges
  WHERE expires_at<clock_timestamp()-interval '1 day' ORDER BY expires_at,id LIMIT 500 FOR UPDATE SKIP LOCKED)
  DELETE FROM identity.login_challenges c USING expired e WHERE c.id=e.id`,
  `WITH expired AS (SELECT digest FROM identity.sessions
  WHERE expires_at<clock_timestamp()-interval '7 days' ORDER BY expires_at,digest LIMIT 500 FOR UPDATE SKIP LOCKED)
  DELETE FROM identity.sessions s USING expired e WHERE s.digest=e.digest`,
  `WITH expired AS (SELECT email FROM identity.login_addresses a
  WHERE last_issued_at<clock_timestamp()-interval '7 days'
  AND NOT EXISTS(SELECT 1 FROM identity.login_challenges c WHERE c.email=a.email)
  ORDER BY last_issued_at,email LIMIT 500 FOR UPDATE SKIP LOCKED)
  DELETE FROM identity.login_addresses a USING expired e WHERE a.email=e.email`,
 }
 worked:=false
 for _,q:=range queries{
  res,e:=p.DB.ExecContext(ctx,q);if e!=nil{return worked,e}
  n,e:=res.RowsAffected();if e!=nil{return worked,e};worked=worked||n>0
 }
 return worked,nil
}
