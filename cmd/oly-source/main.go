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
 "github.com/venomimonstro/Olya_poisk_new/internal/mapsimport"
)

func run(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-source list|register|approve|revoke|reviews|accept-review|reject-review|import|import-reviewed|seed|queue|archive-plan|archive-import|archive-withdraw|serve [options]")}
 action:=args[0]
 if action!="list"&&action!="register"&&action!="approve"&&action!="revoke"&&action!="reviews"&&action!="accept-review"&&action!="reject-review"&&action!="import"&&action!="import-reviewed"&&action!="seed"&&action!="queue"&&action!="serve"&&action!="archive-plan"&&action!="archive-import"&&action!="archive-withdraw"&&action!="catalog-step"&&action!="maps-step"{return errors.New("invalid source command")}
 fs:=flag.NewFlagSet(action,flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 origin:=fs.String("origin","","exact source origin")
 id:=fs.Int64("id",0,"source ID")
 expected:=fs.Int64("expected-version",0,"observed policy version")
 reason:=fs.String("reason","","review reference, no secrets")
 limit:=fs.Int("limit",50,"discovery cap (policy) or page size (list)")
 after:=fs.Int64("after",0,"list cursor")
 input:=fs.String("input","","bounded text file of origins or CDX JSONL")
 archiveHash:=fs.String("archive-sha256","","reviewed archive plan SHA256")
 target:=fs.String("url","","normalized seed URL")
 kind:=fs.String("kind","page","page or sitemap")
 listen:=fs.String("listen","127.0.0.1:8090","private operator UI")
 opsSnapshot:=fs.Bool("ops-dashboard",false,"read-only fixed infrastructure snapshot")
 secretFile:=fs.String("secret-file","","private UI password file")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0||*opsSnapshot&&action!="serve"{return errors.New("invalid options")}
 var archive sourceadmin.ArchivePlan
 if action=="archive-plan"||action=="archive-import"{
  f,err:=os.Open(*input);if err!=nil{return errors.New("archive input unavailable")};defer f.Close();st,err:=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Size()>1<<20{return errors.New("bounded CDX JSONL file required")}
  archive,err=sourceadmin.ParseCDX(f,*origin,time.Now().UTC());if err!=nil{return errors.New("invalid or empty archive plan")}
  if action=="archive-plan"{return json.NewEncoder(os.Stdout).Encode(archive)}
  if os.Getenv("AIONET_ARCHIVE_CONFIRM")!="REVIEWED_ARCHIVE_RIGHTS_OPT_OUT_AND_PLAN"||*id<1||*expected<1||*archiveHash!=archive.SHA256{return errors.New("explicit archive rights and exact plan review required")}
 }
 if action=="archive-withdraw"&&os.Getenv("AIONET_ARCHIVE_WITHDRAW")!="REVIEWED_UNCLAIMED_ARCHIVE_JOBS_ONLY"{return errors.New("explicit archive withdrawal review required")}
 if *dsnFile==""{return errors.New("missing DSN")}
 if (action=="approve"||action=="import-reviewed")&&os.Getenv("AIONET_SOURCE_APPROVAL")!="REVIEWED_CRAWL_AND_REUSE_RIGHTS"{return errors.New("explicit rights review required")}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_source_admin",false);if e!=nil{return e};defer db.Close()
 if action=="maps-step"{key,e:=runtimecfg.ReadSecret(*secretFile);if e!=nil{return errors.New("2GIS API key unavailable")};c,cancel:=context.WithTimeout(ctx,65*time.Second);defer cancel();return mapsimport.Step(c,db,key)}
 if action=="catalog-step"{return sourceadmin.RunCatalog(ctx,sourceadmin.Store{DB:db})}
 if action=="serve"{
  secret,e:=runtimecfg.ReadSecret(*secretFile);if e!=nil{return e};h,e:=sourceadmin.NewAdmin(sourceadmin.Store{DB:db},*listen,secret);if e!=nil{return e}
  if origin:=os.Getenv("AIONET_ADMIN_HTTPS_ORIGIN");origin!=""{if e=h.SetProxyOrigin(origin);e!=nil{return e}}
  if *opsSnapshot{h.SetOpsSnapshot("/etc/oly/ops/snapshot.json")}
  l,e:=net.Listen("tcp",*listen);if e!=nil{return errors.New("private listener unavailable")};defer l.Close()
  db.SetMaxOpenConns(2);db.SetMaxIdleConns(1)
  srv:=&http.Server{Handler:h,ReadHeaderTimeout:2*time.Second,ReadTimeout:5*time.Second,WriteTimeout:60*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
  done:=make(chan error,1);go func(){done<-srv.Serve(l)}()
  select{case <-ctx.Done():stop,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();e=srv.Shutdown(stop);if e!=nil{srv.Close()};<-done;return e;case <-done:return errors.New("private listener stopped")}
 }
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 s:=sourceadmin.Store{DB:db}
 var output any
 switch action{
 case "list":output,e=s.List(ctx,*after,*limit)
 case "import","import-reviewed":
  f,err:=os.Open(*input);if err!=nil{return errors.New("source input unavailable")};defer f.Close();st,err:=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Size()>sourceadmin.MaxImportBytes{return errors.New("bounded regular file required")};raw,err:=io.ReadAll(io.LimitReader(f,sourceadmin.MaxImportBytes+1));if err!=nil{return errors.New("source input unavailable")};if action=="import-reviewed"{var imported []sourceadmin.Imported;var activation []sourceadmin.BulkResult;imported,activation,e=s.ImportReviewed(ctx,string(raw),*reason,*limit);output=map[string]any{"imported":imported,"activation":activation}}else{output,e=s.Import(ctx,string(raw),*reason)}
 case "archive-import":output,e=s.ImportArchive(ctx,*id,*expected,archive,*reason)
 case "archive-withdraw":var n int;n,e=s.WithdrawArchive(ctx,*id,*expected,*archiveHash,*reason);output=map[string]int{"withdrawn":n}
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
