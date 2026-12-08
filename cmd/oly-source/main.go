// oly-source is a local trusted operator command. It never grants approval
// implicitly, changes host networking, or exposes an administrative listener.
package main

import (
 "context"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
 "github.com/venomimonstro/Olya_poisk_new/internal/sourceadmin"
)

func run(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-source list|register|approve|revoke|reviews|accept-review|reject-review|import|seed|queue|serve [options]")}
 action:=args[0]
 if action!="list"&&action!="register"&&action!="approve"&&action!="revoke"&&action!="reviews"&&action!="accept-review"&&action!="reject-review"&&action!="import"&&action!="seed"&&action!="queue"&&action!="serve"{return errors.New("invalid source command")}
 fs:=flag.NewFlagSet(action,flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 origin:=fs.String("origin","","exact source origin")
 id:=fs.Int64("id",0,"source ID")
 expected:=fs.Int64("expected-version",0,"observed policy version")
 reason:=fs.String("reason","","review reference, no secrets")
 limit:=fs.Int("limit",50,"discovery cap (policy) or page size (list)")
 after:=fs.Int64("after",0,"list cursor")
 input:=fs.String("input","","bounded text file of origins")
 target:=fs.String("url","","normalized seed URL")
 kind:=fs.String("kind","page","page or sitemap")
 listen:=fs.String("listen","127.0.0.1:8090","private operator UI")
 secretFile:=fs.String("secret-file","","private UI password file")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0||*dsnFile==""{return errors.New("invalid options")}
 if action=="approve"&&os.Getenv("AIONET_SOURCE_APPROVAL")!="REVIEWED_CRAWL_AND_REUSE_RIGHTS"{return errors.New("explicit rights review required")}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_source_admin",false);if e!=nil{return e};defer db.Close()
 if action=="serve"{
  secret,e:=runtimecfg.ReadSecret(*secretFile);if e!=nil{return e};h,e:=sourceadmin.NewAdmin(sourceadmin.Store{DB:db},*listen,secret);if e!=nil{return e}
  l,e:=net.Listen("tcp",*listen);if e!=nil{return errors.New("private listener unavailable")};defer l.Close()
  db.SetMaxOpenConns(2);db.SetMaxIdleConns(1)
  srv:=&http.Server{Handler:h,ReadHeaderTimeout:2*time.Second,ReadTimeout:5*time.Second,WriteTimeout:10*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
  done:=make(chan error,1);go func(){done<-srv.Serve(l)}()
  select{case <-ctx.Done():stop,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();e=srv.Shutdown(stop);if e!=nil{srv.Close()};<-done;return e;case <-done:return errors.New("private listener stopped")}
 }
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 s:=sourceadmin.Store{DB:db}
 var output any
 switch action{
 case "list":output,e=s.List(ctx,*after,*limit)
 case "import":
  f,err:=os.Open(*input);if err!=nil{return errors.New("source input unavailable")};defer f.Close();st,err:=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Size()>64<<10{return errors.New("bounded regular file required")};raw,err:=io.ReadAll(io.LimitReader(f,(64<<10)+1));if err!=nil{return errors.New("source input unavailable")};output,e=s.Import(ctx,string(raw),*reason)
 case "seed":output,e=s.Seed(ctx,*id,*expected,*target,*kind,*reason)
 case "queue":output,e=s.Queue(ctx,*id)
 case "reviews":output,e=s.PendingReviews(ctx,*after,*limit)
 case "accept-review","reject-review":
  decision:="rejected";if action=="accept-review"{decision="accepted"}
  var state string;state,e=s.DecideReview(ctx,*id,decision,*reason);output=map[string]any{"id":*id,"decision":state}
 case "register":
  var v int64;v,e=s.Register(ctx,*origin,*reason);output=map[string]any{"id":v,"approved":false}
 default:
  var v int64;v,e=s.Policy(ctx,*id,*expected,action=="approve",*limit,*reason);output=map[string]any{"id":*id,"policy_version":v,"approved":action=="approve"}
 }
 if e!=nil{return errors.New("source operation rejected; review policy version, scope and protected database diagnostics")}
 return json.NewEncoder(os.Stdout).Encode(output)
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
