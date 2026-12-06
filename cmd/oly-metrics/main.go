// oly-metrics runs either a private collector or a separate retention job.
package main

import (
 "context"
 "errors"
 "flag"
 "fmt"
 "net"
 "net/http"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/metrics"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)

func run(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-metrics collect|retain -config /absolute/config.json")}
 mode:=args[0]
 fs:=flag.NewFlagSet(mode,flag.ContinueOnError);path:=fs.String("config","","absolute configuration path")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0{return errors.New("unexpected arguments")}
 c,e:=runtimecfg.LoadMetrics(*path,mode);if e!=nil{return e}
 dsn,e:=runtimecfg.ReadSecret(c.PostgresDSNFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,c.PostgresRole,false);if e!=nil{return e};defer db.Close()
 if mode=="retain"{
  ctx,cancel:=context.WithTimeout(ctx,2*time.Minute);defer cancel()
  p:=metrics.Pruner{DB:db}
  for i:=0;i<100;i++{
   worked,e:=p.Step(ctx);if e!=nil{return errors.New("metrics retention failed")}
   if !worked{return nil}
  }
  // At most 50,000 expired rows from each table per run.
  return nil
 }
 handler,e:=metrics.NewHandler(metrics.Postgres{DB:db},c.Parallel);if e!=nil{return e}
 l,e:=net.Listen("tcp",c.Listen);if e!=nil{return errors.New("collector listener failed")};defer l.Close()
 s:=&http.Server{Handler:handler,ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:5*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-s.Serve(l)}()
 select{
 case <-ctx.Done():
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  e=s.Shutdown(c);if e!=nil{s.Close()}
  if err:=<-done;err!=nil&&!errors.Is(err,http.ErrServerClosed){return errors.New("collector failed")}
  return e
 case <-done:s.Close();return errors.New("collector listener stopped")
 }
}
func main(){
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}
}
