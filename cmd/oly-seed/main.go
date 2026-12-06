// oly-seed imports normalized URLs for already approved origins only.
// Separate operator credential; cannot approve sources or alter indexed data.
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
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/frontier"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
func run(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("oly-seed",flag.ContinueOnError)
 dsnFile:=fs.String("dsn-file","","private absolute DSN file")
 input:=fs.String("input","","bounded seed JSONL file")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*input==""||*dsnFile==""{return errors.New("input and dsn-file required")}
 f,e:=os.Open(*input);if e!=nil{return errors.New("seed input unavailable")};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular(){return errors.New("regular input file required")}
 rows,e:=discovery.ReadSeeds(f);if e!=nil{return e}
 dsn,e:=runtimecfg.ReadSecret(*dsnFile);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,dsn,"oly_seed",false);if e!=nil{return e};defer db.Close()
 s:=frontier.Store{DB:db}
 admitted,skipped,failed:=0,0,0
 for _,row:=range rows{
  if ctx.Err()!=nil{break}
  c,cancel:=context.WithTimeout(ctx,5*time.Second)
  _,ok,e:=s.Admit(c,row.OriginID,row.URL,row.Priority,time.Now().UTC());cancel()
  if e!=nil{failed++;continue};if ok{admitted++}else{skipped++}
 }
 if e=json.NewEncoder(os.Stdout).Encode(map[string]int{"total":len(rows),"admitted":admitted,"duplicate_or_capacity":skipped,"failed":failed,"unprocessed":len(rows)-admitted-skipped-failed});e!=nil{return e}
 if failed>0||ctx.Err()!=nil{return errors.New("seed batch incomplete; review counts and retry safely")}
 return nil
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
