package main

import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "os"
 "regexp"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
var projectUUID=regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
func runPlan(ctx context.Context,args []string)error{
 if len(args)==0||(args[0]!="grant"&&args[0]!="revoke"){return errors.New("usage: oly-service plan grant|revoke [options]")}
 action:=args[0]
 fs:=flag.NewFlagSet("plan "+action,flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 project:=fs.String("project","","project UUID")
 product:=fs.String("product","","site_search or business_search")
 reference:=fs.String("reference","","reviewed grant or revocation reference")
 days:=fs.Int("days",0,"grant duration in days")
 limit:=fs.Int("limit",0,"monthly quota: 500, 10000, 50000")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0||*dsnFile==""||!projectUUID.MatchString(*project)||(*product!="site_search"&&*product!="business_search")||
 !utf8.ValidString(*reference)||strings.TrimSpace(*reference)==""||len(*reference)>512||strings.IndexFunc(*reference,unicode.IsControl)>=0{return errors.New("invalid plan configuration")}
 if os.Getenv("AIONET_PLAN_OPERATOR")!="REVIEWED_MANUAL_ENTITLEMENT"{return errors.New("explicit manual entitlement review required")}
 var expiry any
 if action=="grant"{
  if *days<1||*days>365||(*limit!=500&&*limit!=10000&&*limit!=50000){return errors.New("invalid plan bounds")}
  expiry=time.Now().UTC().Add(time.Duration(*days)*24*time.Hour)
 }else if *days!=0||*limit!=0{return errors.New("revoke accepts no quota or duration")}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_plan_admin",false);if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 _,e=db.ExecContext(ctx,"SELECT commercial.set_plan($1::uuid,$2,$3,$4::timestamptz,$5,$6)",*project,*product,action=="grant",expiry,*limit,strings.TrimSpace(*reference))
 if e!=nil{return errors.New("plan operation rejected; inspect protected database diagnostics")}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"project":*project,"product":*product,"action":action,"manual_entitlement":true,"payment_processed":false})
}
