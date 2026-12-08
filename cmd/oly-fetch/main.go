// oly-fetch is a dedicated outbound network agent with no database secrets.
// It accepts only the systemd-provided private Unix socket.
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
 "strconv"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetchrpc"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)

func activatedListener()(net.Listener,error){
 if os.Getenv("LISTEN_PID")!=strconv.Itoa(os.Getpid())||os.Getenv("LISTEN_FDS")!="1"{return nil,errors.New("one systemd socket required")}
 f:=os.NewFile(3,"oly-fetch-socket")
 if f==nil{return nil,errors.New("missing socket")}
 l,e:=net.FileListener(f);f.Close()
 if e!=nil{return nil,errors.New("invalid socket")}
 if _,ok:=l.(*net.UnixListener);!ok{l.Close();return nil,errors.New("Unix socket required")}
 return l,nil
}
func run(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("oly-fetch",flag.ContinueOnError);path:=fs.String("config","","absolute configuration path")
 if e:=fs.Parse(args);e!=nil{return e};if fs.NArg()!=0{return errors.New("unexpected arguments")}
 cfg,blocked,e:=runtimecfg.LoadFetch(*path);if e!=nil{return e}
 token,e:=runtimecfg.ReadSecret(cfg.TokenFile);if e!=nil{return e}
 resolver:=&net.Resolver{PreferGo:true,StrictErrors:true,Dial:func(ctx context.Context,network,_ string)(net.Conn,error){
  if network!="udp"&&network!="tcp"{return nil,errors.New("unsupported DNS transport")}
  return (&net.Dialer{Timeout:2*time.Second}).DialContext(ctx,network,net.JoinHostPort(cfg.DNSResolver,"53"))
 }}
 h,e:=fetchrpc.NewHandlerWithTransport(token,blocked,cfg.Parallel,resolver,cfg.ReuseConnections);if e!=nil{return e}
 l,e:=activatedListener();if e!=nil{return e};defer l.Close()
 s:=&http.Server{Handler:h,ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:20*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-s.Serve(l)}()
 select{
 case <-ctx.Done():
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  e=s.Shutdown(c);if e!=nil{s.Close()}
  if err:=<-done;err!=nil&&!errors.Is(err,http.ErrServerClosed){return errors.New("fetch server failed")}
  return e
 case <-done:s.Close();return errors.New("fetch listener stopped")
 }
}
func main(){
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}
}
