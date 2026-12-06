package ai

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
)
var ErrBudget=errors.New("AI budget unavailable")
type Reservation struct{ID string;Maximum int64}
type Budget interface{
 Reserve(context.Context)(Reservation,error)
 Settle(context.Context,Reservation,int64)error
 Unknown(context.Context,Reservation)error
}
type PostgresBudget struct{DB *sql.DB}
func(b PostgresBudget) Reserve(ctx context.Context)(Reservation,error){
 if b.DB==nil{return Reservation{},ErrBudget}
 var nonce [16]byte;if _,e:=rand.Read(nonce[:]);e!=nil{return Reservation{},e}
 tx,e:=b.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return Reservation{},e};defer tx.Rollback()
 var month,current string;var cap,per,spent,reserved int64;var in int;var enabled,paused bool
 e=tx.QueryRowContext(ctx,`SELECT to_char(budget_month,'YYYY-MM-DD'),monthly_cap,per_request_cap,spent,reserved,inflight,enabled,paused FROM ai.budget WHERE singleton FOR UPDATE`).Scan(&month,&cap,&per,&spent,&reserved,&in,&enabled,&paused)
 if e!=nil{return Reservation{},e};if !enabled||paused{return Reservation{},ErrBudget}
 if e=tx.QueryRowContext(ctx,"SELECT to_char(date_trunc('month',clock_timestamp() AT TIME ZONE 'UTC'),'YYYY-MM-DD')").Scan(&current);e!=nil{return Reservation{},e}
 if current<month{return Reservation{},ErrBudget}
 if current>month{if in!=0||reserved!=0{return Reservation{},ErrBudget};spent=0}
 if in>=2||spent>cap||reserved>cap-spent||per>cap-spent-reserved{return Reservation{},ErrBudget}
 r:=Reservation{hex.EncodeToString(nonce[:]),per}
 if _,e=tx.ExecContext(ctx,"INSERT INTO ai.requests(id,budget_month,reserved_amount,state) VALUES($1,$2::date,$3,'reserved')",r.ID,current,per);e!=nil{return Reservation{},e}
 if _,e=tx.ExecContext(ctx,"UPDATE ai.budget SET budget_month=$1::date,spent=$2,reserved=$3,inflight=$4 WHERE singleton",current,spent,reserved+per,in+1);e!=nil{return Reservation{},e}
 if e=tx.Commit();e!=nil{return Reservation{},e};return r,nil
}
func(b PostgresBudget) Settle(ctx context.Context,r Reservation,cost int64)error{
 if cost<0||cost>1000000000000{return ErrBudget}
 return b.finish(ctx,r,&cost)
}
func(b PostgresBudget) Unknown(ctx context.Context,r Reservation)error{return b.finish(ctx,r,nil)}
func(b PostgresBudget) finish(ctx context.Context,r Reservation,cost *int64)error{
 if b.DB==nil||len(r.ID)!=32||r.Maximum<=0{return ErrBudget}
 tx,e:=b.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 var month string;var reserved int64;var in int
 if e=tx.QueryRowContext(ctx,"SELECT to_char(budget_month,'YYYY-MM-DD'),reserved,inflight FROM ai.budget WHERE singleton FOR UPDATE").Scan(&month,&reserved,&in);e!=nil{return e}
 var state,reqMonth string;var amount int64;var old sql.NullInt64
 if e=tx.QueryRowContext(ctx,"SELECT state,to_char(budget_month,'YYYY-MM-DD'),reserved_amount,actual_amount FROM ai.requests WHERE id=$1 FOR UPDATE",r.ID).Scan(&state,&reqMonth,&amount,&old);e!=nil{return e}
 if reqMonth!=month||amount!=r.Maximum{return ErrBudget}
 if state=="settled"{if cost!=nil&&old.Valid&&old.Int64==*cost{return tx.Commit()};return ErrBudget}
 if state=="unknown"{if cost==nil{return tx.Commit()};return ErrBudget}
 if state!="reserved"||in<1||reserved<amount{return ErrBudget}
 if cost==nil{
  // Preserve reservation indefinitely and stop new spend until reconciled.
  if _,e=tx.ExecContext(ctx,"UPDATE ai.requests SET state='unknown',finished_at=clock_timestamp() WHERE id=$1",r.ID);e!=nil{return e}
  if _,e=tx.ExecContext(ctx,"UPDATE ai.budget SET paused=true,inflight=inflight-1 WHERE singleton");e!=nil{return e}
 }else{
  if _,e=tx.ExecContext(ctx,"UPDATE ai.requests SET state='settled',actual_amount=$2,finished_at=clock_timestamp() WHERE id=$1",r.ID,*cost);e!=nil{return e}
  if _,e=tx.ExecContext(ctx,"UPDATE ai.budget SET spent=spent+$1,reserved=reserved-$2,inflight=inflight-1,paused=paused OR $1>$2 OR spent+$1+reserved-$2>monthly_cap WHERE singleton",*cost,amount);e!=nil{return e}
 }
 return tx.Commit()
}
