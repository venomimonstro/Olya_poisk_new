package main

import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "os"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
 "github.com/venomimonstro/Olya_poisk_new/internal/wordstat"
)
func runAIAdmin(ctx context.Context,mode string,args []string)error{
 if len(args)==0{return errors.New("admin action required")}
 action:=args[0];fs:=flag.NewFlagSet(action,flag.ContinueOnError)
 dsn:=fs.String("dsn-file","","private DSN")
 cap:=fs.Int64("monthly-micro",500000000,"monthly micro-rubles")
 per:=fs.Int64("request-micro",5000000,"verified worst-case micro-rubles")
 id:=fs.String("id","","reservation ID")
 cost:=fs.Int64("cost-micro",-1,"verified actual micro-rubles")
 evidence:=fs.String("evidence","","provider reconciliation reference")
 phrase:=fs.String("phrase","","reviewed public phrase")
 if e:=fs.Parse(args[1:]);e!=nil{return e};if fs.NArg()!=0{return errors.New("unexpected arguments")}
 role:="oly_ai_operator";if mode=="wordstat-admin"{role="oly_wordstat_operator"}
 secret,e:=runtimecfg.ReadSecret(*dsn);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,secret,role,false);if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 if mode=="ai-admin"{
  switch action{
  case "enable","disable":
   if action=="enable"&&os.Getenv("AIONET_AI_CONFIRM")!="VERIFIED_PROVIDER_SPEND_CAP_AND_PRICE"{return errors.New("provider-side spend cap and pricing review required")}
   _,e=db.ExecContext(ctx,"SELECT ai.configure($1,$2,$3)",action=="enable",*cap,*per)
  case "reconcile":
   if os.Getenv("AIONET_AI_CONFIRM")!="RUNTIME_STOPPED_PROVIDER_LEDGER_REVIEWED"{return errors.New("stop AI runtime and verify provider ledger")}
   _,e=db.ExecContext(ctx,"SELECT ai.reconcile($1,$2,$3)",*id,*cost,*evidence)
  case "list":
   rows,err:=db.QueryContext(ctx,"SELECT id,state,reserved_amount,created_at FROM ai.requests WHERE state IN ('reserved','unknown') ORDER BY created_at LIMIT 100");if err!=nil{return errors.New("reservation list unavailable")};defer rows.Close()
   out:=make([]map[string]any,0,100);for rows.Next(){var id,state string;var amount int64;var at time.Time;if err=rows.Scan(&id,&state,&amount,&at);err!=nil{return errors.New("reservation list unavailable")};out=append(out,map[string]any{"id":id,"state":state,"reserved_micro":amount,"created_at":at})};if rows.Err()!=nil{return errors.New("reservation list unavailable")};return json.NewEncoder(os.Stdout).Encode(out)
  default:return errors.New("invalid AI operation")
  }
 }else{
  switch action{
  case "allow","disable":
   p:=wordstat.Phrase(*phrase);if p==""||os.Getenv("AIONET_WORDSTAT_CONFIRM")!="REVIEWED_PUBLIC_NONPERSONAL_PHRASE"{return errors.New("reviewed nonpersonal phrase required")}
   _,e=db.ExecContext(ctx,"SELECT wordstat.set_phrase($1,$2)",p,action=="allow")
  case "prune":var n int64;e=db.QueryRowContext(ctx,"SELECT wordstat.prune()").Scan(&n);if e==nil{return json.NewEncoder(os.Stdout).Encode(map[string]any{"deleted":n})}
  default:return errors.New("invalid Wordstat operation")
  }
 }
 if e!=nil{return errors.New("operator action rejected; inspect protected diagnostics")};return json.NewEncoder(os.Stdout).Encode(map[string]any{"action":action,"accepted":true})
}
