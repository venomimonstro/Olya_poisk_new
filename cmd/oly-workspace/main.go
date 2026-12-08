// oly-workspace is the private AIONET Webmaster runtime.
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

 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
 "github.com/venomimonstro/Olya_poisk_new/internal/webmaster"
 "github.com/venomimonstro/Olya_poisk_new/internal/workspaceweb"
)
func run(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("oly-workspace",flag.ContinueOnError);path:=fs.String("config","","absolute configuration path")
 if e:=fs.Parse(args);e!=nil{return e};if fs.NArg()!=0{return errors.New("unexpected arguments")}
 c,e:=runtimecfg.LoadWorkspace(*path);if e!=nil{return e}
 if c.SyncEnabled&&os.Getenv("AIONET_SYNC_CONFIRM")!="REVIEWED_PRIVATE_SYNC_LIMITS_AND_TLS"{return errors.New("sync enable gate not confirmed")}
 dsn,e:=runtimecfg.ReadSecret(c.PostgresDSNFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,c.PostgresRole,false);if e!=nil{return e};defer db.Close()
 resolver:=&net.Resolver{PreferGo:true,Dial:func(ctx context.Context,network,_ string)(net.Conn,error){
  if network!="udp"&&network!="tcp"{return nil,errors.New("unsupported DNS transport")}
  return (&net.Dialer{Timeout:2*time.Second}).DialContext(ctx,network,c.DNSResolver)
 }}
 handler,e:=workspaceweb.NewWithMetrics(webmaster.Store{DB:db},c.Origin,resolver,c.Parallel,c.MetricsOrigin);if e!=nil{return e}
 l,e:=net.Listen("tcp",c.Listen);if e!=nil{return errors.New("workspace listener failed")};defer l.Close()
 if c.SyncEnabled{handler.EnableSync()}
 s:=&http.Server{Handler:workspaceweb.WrapSync(handler,webmaster.Store{DB:db},c.SyncEnabled),ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:15*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-s.Serve(l)}()
 select{
 case <-ctx.Done():
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  e=s.Shutdown(c);if e!=nil{s.Close()}
  if err:=<-done;err!=nil&&!errors.Is(err,http.ErrServerClosed){return errors.New("workspace service failed")};return e
 case <-done:s.Close();return errors.New("workspace listener stopped")
 }
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
