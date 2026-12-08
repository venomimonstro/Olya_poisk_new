package main

import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "os"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/business"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)

// Offline trusted operator only; never a public upload or automatic approval.
func runBusiness(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-service business list|register|approve|revoke|import|hide-branch [options]")}
 action:=args[0]
 switch action{case "list","register","approve","revoke","import","hide-branch":default:return errors.New("invalid business command")}
 fs:=flag.NewFlagSet(action,flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 id:=fs.Int64("source",0,"source ID")
 branch:=fs.Int64("branch",0,"internal branch ID")
 after:=fs.Int64("after",0,"source cursor")
 limit:=fs.Int("limit",50,"list limit")
 label:=fs.String("label","","public source label")
 reason:=fs.String("reason","","reviewed rights reference or moderation reason")
 days:=fs.Int("days",0,"approval validity in days")
 input:=fs.String("input","","bounded JSONL input")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0||*dsnFile==""{return errors.New("invalid options")}
 if (action=="approve"||action=="import")&&os.Getenv("AIONET_BUSINESS_RIGHTS")!="REVIEWED_PUBLIC_BUSINESS_DATA"{return errors.New("explicit public data rights review required")}
 var rows []business.Row
 if action=="import"{
  f,e:=os.Open(*input);if e!=nil{return errors.New("business input unavailable")};defer f.Close()
  st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>business.MaxImportBytes{return errors.New("bounded regular file required")}
  rows,e=business.ParseJSONL(f,time.Now());if e!=nil{return errors.New("invalid business input")}
 }
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_business_operator",false);if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(ctx,60*time.Second);defer cancel()
 o:=business.Operator{DB:db};var out any
 switch action{
 case "list":out,e=o.Sources(ctx,*after,*limit)
 case "register":var source int64;source,e=o.Register(ctx,*label,*reason);out=map[string]any{"source":source,"approved":false}
 case "approve","revoke":e=o.Review(ctx,*id,action=="approve",*days,*reason);out=map[string]any{"source":*id,"approved":action=="approve"}
 case "hide-branch":e=o.Hide(ctx,*id,*branch,*reason);out=map[string]any{"source":*id,"branch":*branch,"hidden":true}
 case "import":e=(business.Importer{DB:db}).Import(ctx,*id,rows);out=map[string]any{"source":*id,"processed":len(rows)}
 }
 if e!=nil{return errors.New("business operation rejected; inspect protected diagnostics")}
 return json.NewEncoder(os.Stdout).Encode(out)
}
