package commercial

import (
 "context"
 "crypto/subtle"
 "database/sql"
 "errors"
)

type Grant struct{Project,Product,Origin string}
type Access struct{DB *sql.DB}

// Reserve charges an authorized attempt before expensive work. No automatic
// refunds on backend failure; this prevents quota bypass by repeated aborts.
// Confirm rechecks key, entitlement and property before returning data.
func(a Access) Reserve(ctx context.Context,key Key,product string)(Grant,error){return a.check(ctx,key,product,true)}
func(a Access) Confirm(ctx context.Context,key Key,product string,expected Grant)error{
 g,e:=a.check(ctx,key,product,false);if e!=nil{return e}
 if g!=expected{return ErrDenied};return nil
}
func(a Access) check(ctx context.Context,key Key,product string,charge bool)(Grant,error){
 var g Grant
 if a.DB==nil||!idPattern.MatchString(key.ID)||key.Digest==[32]byte{}||product!="site_search"&&product!="business_search"{return g,ErrDenied}
 tx,e:=a.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return g,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='500ms'");e!=nil{return g,e}
 var digest []byte;var property string
 e=tx.QueryRowContext(ctx,`SELECT digest,project_id::text,product,coalesce(property_id::text,''),coalesce(origin,'') FROM commercial.api_keys
 WHERE id=$1 AND product=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`,key.ID,product).Scan(&digest,&g.Project,&g.Product,&property,&g.Origin)
 if errors.Is(e,sql.ErrNoRows){return Grant{},ErrDenied};if e!=nil{return Grant{},e}
 if subtle.ConstantTimeCompare(digest,key.Digest[:])!=1{return Grant{},ErrDenied}
 var month string;var used,limit int
 e=tx.QueryRowContext(ctx,`SELECT to_char(budget_month,'YYYY-MM-DD'),used,monthly_limit FROM commercial.entitlements
 WHERE project_id=$1::uuid AND product=$2 AND revoked_at IS NULL AND active_until>clock_timestamp() FOR UPDATE`,g.Project,g.Product).Scan(&month,&used,&limit)
 if errors.Is(e,sql.ErrNoRows){return Grant{},ErrDenied};if e!=nil{return Grant{},e}
 if product=="site_search"{
  var yes bool
  if e=tx.QueryRowContext(ctx,"SELECT analytics.property_eligible($1::uuid,$2::uuid,$3)",property,g.Project,g.Origin).Scan(&yes);e!=nil{return Grant{},e}
  if !yes{return Grant{},ErrDenied}
 }
 if charge{
  var day,today,currentMonth string;var total,cap int
  if e=tx.QueryRowContext(ctx,"SELECT to_char(budget_day,'YYYY-MM-DD'),used,daily_limit FROM commercial.api_budget WHERE singleton FOR UPDATE").Scan(&day,&total,&cap);e!=nil{return Grant{},e}
  if e=tx.QueryRowContext(ctx,`SELECT to_char(n,'YYYY-MM-DD'),to_char(date_trunc('month',n),'YYYY-MM-DD') FROM (SELECT clock_timestamp() AT TIME ZONE 'UTC' AS n) x`).Scan(&today,&currentMonth);e!=nil{return Grant{},e}
  if today<day||currentMonth<month{return Grant{},errors.New("quota clock rollback")}
  if today>day{total=0};if currentMonth>month{used=0}
  if total>=cap||used>=limit{return Grant{},ErrQuota}
  if _,e=tx.ExecContext(ctx,"UPDATE commercial.entitlements SET budget_month=$3::date,used=$4 WHERE project_id=$1::uuid AND product=$2",g.Project,g.Product,currentMonth,used+1);e!=nil{return Grant{},e}
  if _,e=tx.ExecContext(ctx,"UPDATE commercial.api_budget SET budget_day=$1::date,used=$2 WHERE singleton",today,total+1);e!=nil{return Grant{},e}
 }
 if e=tx.Commit();e!=nil{return Grant{},e};return g,nil
}
