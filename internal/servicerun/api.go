package servicerun

import(
 "context"
 "database/sql"
 "errors"
 "net"
 "net/http"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/business"
 "github.com/venomimonstro/Olya_poisk_new/internal/commercial"
 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)

func RunAPI(ctx context.Context,auth,read,businessDB *sql.DB,cfg SearchConfig)error{
 if auth==nil||read==nil||businessDB==nil||cfg.RegistryLimit<1||cfg.RegistryLimit>500000||cfg.Concurrency<1||cfg.Concurrency>8{return errors.New("invalid API runtime dependencies")}
 host,_,e:=net.SplitHostPort(cfg.Listen);ip:=net.ParseIP(host)
 if e!=nil||ip==nil||!ip.IsLoopback(){return errors.New("API listener must be loopback")}
 r,e:=publication.New(cfg.RegistryLimit);if e!=nil{return e}
 syncer,e:=publication.NewSynchronizer(r,publication.PostgresSource{DB:read});if e!=nil{return e}
 index,e:=search.NewManticore(cfg.IndexEndpoint,cfg.IndexUser,cfg.IndexPassword);if e!=nil{return e}
 engine,e:=search.New(index,r,cfg.Concurrency);if e!=nil{return e}
 handler,e:=commercial.NewHandlerWithGrowth(commercial.Access{DB:auth},engine,business.Searcher{DB:businessDB},cfg.Concurrency,cfg.GrowthOrigin);if e!=nil{return e}
 if e=syncer.Step(ctx);e!=nil{return e}
 loop,e:=NewPublicationLoop(syncer);if e!=nil{return e}
 l,e:=net.Listen("tcp",cfg.Listen);if e!=nil{return e};defer l.Close()
 s:=&http.Server{Handler:handler,ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:5*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:8192}
 return together(ctx,loop.Run,func(c context.Context)error{return serve(c,s,l)})
}
