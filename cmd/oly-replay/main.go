// oly-replay requeues a bounded page of eligible latest revisions. It
// never modifies publication pointers, contacts external sites or drops data.
package main

import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/indexwriter"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
func run(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("oly-replay",flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 after:=fs.Int64("after",0,"last processed document ID")
 limit:=fs.Int("limit",100,"maximum documents to requeue (1–500)")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*dsnFile==""||*after<0||*limit<1||*limit>500{return errors.New("invalid replay configuration")}
 if os.Getenv("AIONET_INDEX_REPLAY")!="REVIEWED_BACKUP_AND_STOPPED_WRITER"{return errors.New("explicit maintenance confirmation required")}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_index_replay",false);if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 last,n,e:=(indexwriter.Postgres{DB:db}).ReplayPage(ctx,*after,*limit)
 if e!=nil{return errors.New("index replay failed; inspect protected database diagnostics")}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"last_document":last,"requeued":n,"cursor_advanced":last>*after,"publication_changed":false})
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
