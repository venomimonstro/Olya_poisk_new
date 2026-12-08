package ai

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "regexp"
)

var ErrBudget=errors.New("AI budget unavailable")
var reservationID=regexp.MustCompile("^[a-f0-9]{32}$")
type Reservation struct{ID string;Maximum int64}
type Budget interface{
 Reserve(context.Context)(Reservation,error)
 Settle(context.Context,Reservation,int64)error
 Unknown(context.Context,Reservation)error
}
type PostgresBudget struct{DB *sql.DB}

func(b PostgresBudget) Reserve(ctx context.Context)(Reservation,error){
 if b.DB==nil{return Reservation{},ErrBudget}
 var nonce [16]byte
 if _,e:=rand.Read(nonce[:]);e!=nil{return Reservation{},e}
 r:=Reservation{ID:hex.EncodeToString(nonce[:])}
 if e:=b.DB.QueryRowContext(ctx,"SELECT ai.reserve_request($1)",r.ID).Scan(&r.Maximum);e!=nil{return Reservation{},e}
 if r.Maximum<1||r.Maximum>1000000000000{return Reservation{},ErrBudget}
 return r,nil
}
func(b PostgresBudget) Settle(ctx context.Context,r Reservation,cost int64)error{
 if cost<0||cost>1000000000000{return ErrBudget}
 return b.finish(ctx,r,cost)
}
func(b PostgresBudget) Unknown(ctx context.Context,r Reservation)error{return b.finish(ctx,r,nil)}
func(b PostgresBudget) finish(ctx context.Context,r Reservation,cost any)error{
 if b.DB==nil||!reservationID.MatchString(r.ID)||r.Maximum<1||r.Maximum>1000000000000{return ErrBudget}
 _,e:=b.DB.ExecContext(ctx,"SELECT ai.finish_request($1,$2,$3)",r.ID,r.Maximum,cost)
 return e
}
