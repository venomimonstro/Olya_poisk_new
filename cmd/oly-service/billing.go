package main

import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "net"
 "net/http"
 "os"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/billing"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
func runBilling(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-service billing offer|serve|recover [options]")}
 mode:=args[0];if mode!="offer"&&mode!="serve"&&mode!="recover"{return errors.New("invalid billing command")}
 fs:=flag.NewFlagSet(mode,flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private DSN file")
 product:=fs.String("product","","site_search or business_search")
 limit:=fs.Int("limit",0,"monthly limit")
 amount:=fs.Int("amount-minor",0,"price in kopecks")
 enable:=fs.Bool("enable",false,"publish offer")
 shop:=fs.String("shop","","merchant account ID")
 secretFile:=fs.String("secret-file","","private provider secret file")
 returnURL:=fs.String("return-url","","HTTPS workspace URL")
 proxy:=fs.String("proxy","http://127.0.0.1:3128","restricted local CONNECT proxy")
 listen:=fs.String("listen","127.0.0.1:8086","webhook listener")
 order:=fs.String("order","","order UUID for recovery")
 provider:=fs.String("payment","","provider payment UUID for recovery")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0||*dsnFile==""{return errors.New("invalid billing options")}
 if os.Getenv("AIONET_BILLING_CONFIRM")!="REVIEWED_MERCHANT_AND_FISCAL_PROFILE"{return errors.New("explicit billing/fiscal review required")}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 if mode=="offer"{
  db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_plan_admin",false);if e!=nil{return e};defer db.Close()
  if _,e=db.ExecContext(ctx,"SELECT commercial.set_offer($1,$2,$3,$4)",*product,*limit,*amount,*enable);e!=nil{return errors.New("offer rejected")}
  return json.NewEncoder(os.Stdout).Encode(map[string]any{"product":*product,"enabled":*enable,"amount_minor":*amount})
 }
 secret,e:=runtimecfg.ReadSecret(*secretFile);if e!=nil{return e}
 c,e:=billing.NewClient(*shop,secret,*returnURL,*proxy);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_billing",false);if e!=nil{return e};defer db.Close();db.SetMaxOpenConns(3);db.SetMaxIdleConns(1)
 w:=billing.Worker{DB:db,Client:c}
 if mode=="recover"{return w.Recover(ctx,*order,*provider)}
 host,port,e:=net.SplitHostPort(*listen);if e!=nil||port==""||port=="0"||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback(){return errors.New("billing listener must be loopback")}
 l,e:=net.Listen("tcp",*listen);if e!=nil{return errors.New("billing listener unavailable")};defer l.Close()
 server:=&http.Server{Handler:w.Webhook(),ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:5*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
 cctx,cancel:=context.WithCancel(ctx);defer cancel()
 jobs:=make(chan error,1);go func(){jobs<-w.Run(cctx)}()
 done:=make(chan error,1);go func(){done<-server.Serve(l)}()
 select{case <-ctx.Done():case <-done:cancel();<-jobs;return errors.New("billing listener stopped");case <-jobs:server.Close();return errors.New("billing worker stopped")}
 cancel();shutdown,stop:=context.WithTimeout(context.Background(),5*time.Second);defer stop()
 e=server.Shutdown(shutdown);if e!=nil{server.Close()};<-done;<-jobs;return e
}
