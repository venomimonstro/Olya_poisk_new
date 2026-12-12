package main
import(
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
 "github.com/venomimonstro/Olya_poisk_new/internal/olychat"
 "github.com/venomimonstro/Olya_poisk_new/internal/projectstats"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
)
func run(ctx context.Context)error{
 origin:=flag.String("origin","","public HTTPS origin");admin:=flag.String("admin-origin","","admin HTTPS origin")
 dsn:=flag.String("dsn-file","","protected DSN");secret:=flag.String("admin-secret-file","","protected operator password")
 flag.Parse();if flag.NArg()!=0{return errors.New("invalid arguments")}
 raw,e:=runtimecfg.ReadSecret(*dsn);if e!=nil{return e}
 password,e:=runtimecfg.ReadSecret(*secret);if e!=nil{return e}
 db,e:=runtimecfg.OpenDB(ctx,raw,"oly_chat",false);if e!=nil{return e};defer db.Close();db.SetMaxOpenConns(4)
 app,e:=olychat.New(db,*origin,*admin,password);if e!=nil{return e}
 if e=app.SetPublicDomain(os.Getenv("AIONET_PUBLIC_DOMAIN"));e!=nil{return e}
 l,e:=net.Listen("tcp","127.0.0.1:8092");if e!=nil{return e};defer l.Close()
 go app.RunCleanup(ctx)
 srv:=&http.Server{Handler:projectstats.New("chat").Wrap(app),ReadHeaderTimeout:3*time.Second,ReadTimeout:8*time.Second,WriteTimeout:140*time.Second,IdleTimeout:20*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-srv.Serve(l)}()
 select{case <-ctx.Done():c,cancel:=context.WithTimeout(context.Background(),140*time.Second);defer cancel();e=srv.Shutdown(c);if e!=nil{srv.Close()};<-done;return e
 case e=<-done:return e}
}
func main(){ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();if e:=run(ctx);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
