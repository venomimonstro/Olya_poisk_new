// oly-index-check audits one bounded page of immutable revisions.
// Repair mode requires a separately reviewed maintenance window.
package main

import (
 "context"
 "encoding/json"
 "encoding/hex"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
 "github.com/venomimonstro/Olya_poisk_new/internal/indexwriter"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
func run(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("oly-index-check",flag.ContinueOnError)
 config:=fs.String("config","","absolute private configuration file")
 mode:=fs.String("mode","reconcile","reconcile|sweep|gc|storage|scrub")
 hashAfter:=fs.String("hash-after","","CAS scrub cursor (64 lowercase hex digits)")
 gcDSN:=fs.String("gc-dsn-file","","dedicated private GC DSN (gc only)")
 after:=fs.Int64("after",0,"last fully processed revision ID")
 limit:=fs.Int("limit",10,"maximum revisions per page (1–50)")
 apply:=fs.Bool("apply",false,"repair missing rows and delete superseded rows")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*after<0||*limit<1||*limit>50{return errors.New("invalid reconciliation options")}
 if *mode=="storage"||*mode=="scrub"{
  if *config!=""||*gcDSN==""||*apply||*after!=0||*mode=="storage"&&*hashAfter!=""{return errors.New("storage/scrub require read-only GC DSN and no index config")}
  cursor,err:=hex.DecodeString(*hashAfter);if err!=nil||len(cursor)!=0&&len(cursor)!=32||hex.EncodeToString(cursor)!=*hashAfter{return errors.New("invalid hash cursor")}
  return auditStorage(ctx,*mode,*gcDSN,cursor,*limit)
 }
 if *config==""||*hashAfter!=""{return errors.New("invalid reconciliation config")}
 if *mode!="reconcile"&&*mode!="sweep"&&*mode!="gc"||(*mode=="gc")!=(*gcDSN!=""){return errors.New("invalid maintenance mode")}
 if *apply&&os.Getenv("AIONET_INDEX_RECONCILE")!="REVIEWED_BACKUP_AND_ALL_WRITERS_STOPPED"{return errors.New("explicit maintenance confirmation required")}
 if *apply&&(*mode=="sweep"||*mode=="gc")&&os.Getenv("AIONET_INDEX_CORPUS_CONFIRM")!="SAME_CORPUS_ALL_MUTATORS_STOPPED"{return errors.New("explicit same-corpus maintenance confirmation required")}
 c,e:=runtimecfg.Load(*config,"worker");if e!=nil{return e}
 if c.PostgresRole!="oly_index_reconcile"{return errors.New("dedicated reconciliation role required")}
 dsn,e:=runtimecfg.ReadSecret(c.PostgresDSNFile);if e!=nil{return e}
 password,e:=runtimecfg.ReadSecret(c.IndexPasswordFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,c.PostgresRole,true);if e!=nil{return e};defer db.Close()
 codec,e:=contentcodec.New(c.CompressionLevel);if e!=nil{return e}
 index,e:=indexwriter.NewManticore(c.IndexEndpoint,c.IndexUser,password);if e!=nil{return e}
 ctx,cancel:=context.WithTimeout(ctx,2*time.Minute);defer cancel()
 var result any
 switch *mode{
 case "reconcile":result,e=indexwriter.ReconcilePage(ctx,indexwriter.ReconcilePostgres{DB:db,Codec:codec},index,*after,*limit,*apply)
 case "sweep":result,e=indexwriter.SweepPage(ctx,indexwriter.ReconcilePostgres{DB:db},index,*after,*limit,*apply)
 case "gc":
  secret,err:=runtimecfg.ReadSecret(*gcDSN);if err!=nil{return err}
  gcDB,err:=runtimecfg.OpenDB(ctx,secret,"oly_index_gc",!*apply);if err!=nil{return err};defer gcDB.Close()
  result,e=indexwriter.GCPage(ctx,indexwriter.GCPostgres{DB:gcDB},index,*after,*limit,*apply)
 }
 if err:=json.NewEncoder(os.Stdout).Encode(map[string]any{"mode":*mode,"after":*after,"apply":*apply,"result":result,"complete_page":e==nil,"publication_changed":false});err!=nil{return err}
 if e!=nil{return errors.New("reconciliation page incomplete; resume from last_revision after diagnosis")}
 return nil
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}

func auditStorage(ctx context.Context,mode,file string,cursor []byte,limit int)error{
 secret,e:=runtimecfg.ReadSecret(file);if e!=nil{return e}
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 db,e:=runtimecfg.OpenDB(ctx,secret,"oly_index_gc",true);if e!=nil{return e};defer db.Close()
 db.SetMaxOpenConns(1)
 enc:=json.NewEncoder(os.Stdout)
 if mode=="storage"{result,e:=indexwriter.StorageInventory(ctx,db);if e!=nil{return errors.New("storage inventory unavailable or timed out")};return enc.Encode(result)}
 codec,e:=contentcodec.New(3);if e!=nil{return e}
 result,e:=indexwriter.ScrubPage(ctx,indexwriter.GCPostgres{DB:db},codec,cursor,limit)
 if err:=enc.Encode(map[string]any{"result":result,"complete_page":e==nil,"mutation":false});err!=nil{return err}
 if e!=nil{return errors.New("scrub page incomplete")};if result.Corrupt>0{return errors.New("CAS corruption detected; review protected recovery process")}
 return nil
}
