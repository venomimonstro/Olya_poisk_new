package metrics

import (
 "context"
 "database/sql"
 "errors"
)

type Postgres struct{DB *sql.DB}

// Collect is a trusted internal adapter. Requires a separate collector role
// with reviewed property-verification access under RLS. No broad BYPASSRLS.
// Global quota -> counter -> property -> registered key is the lock order.
// Do not use this adapter as authorization for tenant reports.
func(p Postgres)Collect(ctx context.Context,origin string,event Event)error{
 if !validOrigin(origin)||!valid(event){return ErrRejected}
 if p.DB==nil{return errors.New("metrics unavailable")}
 tx,e:=p.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='500ms'");e!=nil{return e}
 var globalDay,counterDay,today string
 var globalUsed,globalLimit,counterUsed,counterLimit int
 e=tx.QueryRowContext(ctx,"SELECT to_char(budget_day,'YYYY-MM-DD'),used,daily_limit FROM analytics.budget WHERE singleton FOR UPDATE").Scan(&globalDay,&globalUsed,&globalLimit);if e!=nil{return e}
 var property,project string
 e=tx.QueryRowContext(ctx,"SELECT property_id::text,project_id::text,to_char(budget_day,'YYYY-MM-DD'),used,daily_limit FROM analytics.counters WHERE id=$1 AND active FOR UPDATE",event.Counter).Scan(&property,&project,&counterDay,&counterUsed,&counterLimit)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e}
 var approved bool
 e=tx.QueryRowContext(ctx,`SELECT origin=$3 AND revoked_at IS NULL AND verified_at IS NOT NULL AND verification_expires_at>clock_timestamp() FROM workspace.properties WHERE id=$1::uuid AND project_id=$2::uuid FOR SHARE`,property,project,origin).Scan(&approved)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e};if !approved{return ErrRejected}
 var enabled bool
 e=tx.QueryRowContext(ctx,"SELECT active FROM analytics.keys WHERE counter_id=$1 AND kind=$2 AND key=$3 FOR SHARE",event.Counter,event.Kind,event.Key).Scan(&enabled)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e};if !enabled{return ErrRejected}
 var exists bool
 e=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM analytics.events WHERE counter_id=$1 AND event_id=$2)",event.Counter,event.ID).Scan(&exists);if e!=nil{return e}
 if exists{return tx.Commit()}
 if e=tx.QueryRowContext(ctx,"SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD')").Scan(&today);e!=nil{return e}
 if today<globalDay||today<counterDay{return errors.New("metrics clock rollback")}
 if today>globalDay{globalUsed=0};if today>counterDay{counterUsed=0}
 if globalUsed>=globalLimit||counterUsed>=counterLimit{return ErrQuota}
 if _,e=tx.ExecContext(ctx,"INSERT INTO analytics.events(counter_id,event_id,kind,key) VALUES($1,$2,$3,$4)",event.Counter,event.ID,event.Kind,event.Key);e!=nil{return e}
 if _,e=tx.ExecContext(ctx,`INSERT INTO analytics.daily(counter_id,day,kind,key,events) VALUES($1,$2::date,$3,$4,1)
 ON CONFLICT(counter_id,day,kind,key) DO UPDATE SET events=analytics.daily.events+1`,event.Counter,today,event.Kind,event.Key);e!=nil{return e}
 if _,e=tx.ExecContext(ctx,"UPDATE analytics.counters SET budget_day=$2::date,used=$3 WHERE id=$1",event.Counter,today,counterUsed+1);e!=nil{return e}
 if _,e=tx.ExecContext(ctx,"UPDATE analytics.budget SET budget_day=$1::date,used=$2 WHERE singleton",today,globalUsed+1);e!=nil{return e}
 return tx.Commit()
}
