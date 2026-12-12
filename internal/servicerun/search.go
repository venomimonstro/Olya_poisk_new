package servicerun

import(
 "github.com/venomimonstro/Olya_poisk_new/internal/indexcontract"
 "context"
 "database/sql"
 "errors"
 "log"
 "net"
 "net/http"
 "os"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/ai"
 "github.com/venomimonstro/Olya_poisk_new/internal/wordstat"
 "github.com/venomimonstro/Olya_poisk_new/internal/maps"
 "github.com/venomimonstro/Olya_poisk_new/internal/business"
 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
 "github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
 "github.com/venomimonstro/Olya_poisk_new/internal/websearch"
 "github.com/venomimonstro/Olya_poisk_new/internal/projectstats"
)

type SearchConfig struct{
 Listen,IndexEndpoint,IndexUser,IndexPassword string
 RegistryLimit,Concurrency int
 BusinessDB,MapsDB *sql.DB
 MapsTiles bool
 MapsAttribution string
 AIDB,WordstatDB *sql.DB
 AIProvider ai.Provider
 AIOrigin string
 GrowthOrigin string
 Lexicon *search.Lexicon
 Linear *search.LinearModel
 QualityRerank bool
 Beta bool
 PortalOrigin,StatsToken string
 Authority *rankprofile.Profile
 ReloadAuthority func()(*rankprofile.Profile,error)
}

// RunSearch wires the real read adapters, policy synchronization, search
// engine and SSR handler. The caller provisions a strictly read-only pool
// and private network namespace. The listener is loopback-only: Nginx is
// the only intended public entry point.
func RunSearch(ctx context.Context,db *sql.DB,cfg SearchConfig)error{
 if db==nil{return errors.New("missing search database")}
 host,_,err:=net.SplitHostPort(cfg.Listen)
 ip:=net.ParseIP(host)
 if err!=nil||ip==nil||!ip.IsLoopback(){return errors.New("search listener requires literal loopback address")}
 r,err:=publication.New(cfg.RegistryLimit);if err!=nil{return err}
 syncer,err:=publication.NewSynchronizer(r,publication.PostgresSource{DB:db});if err!=nil{return err}
 backend,err:=search.NewManticore(cfg.IndexEndpoint,cfg.IndexUser,cfg.IndexPassword);if err!=nil{return err}
 if err=indexcontract.RequireServing(backend.Capabilities(),indexcontract.ManticoreV1());err!=nil{return err}
 authority:=rankprofile.NewStore(cfg.Authority)
 engine,err:=search.NewWithProfileStore(backend,r,cfg.Concurrency,authority);if err!=nil{return err}
 engine.SetLexicon(cfg.Lexicon)
 vocabulary:=&search.WebVocabulary{};engine.SetWebVocabulary(vocabulary)
 engine.SetPresentationSource(search.PostgresPresentation{DB:db})
 engine.SetDuplicateSource(search.PostgresDuplicates{DB:db})
 tuning:=&search.TuningCache{};engine.SetTuning(tuning)
 coverage:=&websearch.IndexCoverage{}
 if cfg.Linear!=nil{if cfg.Beta||!cfg.QualityRerank{return errors.New("LTR requires private quality profile")};if err=engine.SetLinearModel(cfg.Linear);err!=nil{return err}}
 if cfg.QualityRerank{engine.SetQualitySource(search.PostgresQuality{DB:db})}
 handler,err:=websearch.NewWithDirectory(engine,cfg.BusinessDB!=nil);if err!=nil{return err}
 handler.SetIndexCoverage(coverage)
 counter:=&websearch.ProjectCounter{};handler.SetProjectCounter(counter)
 handler.SetProducts(search.PostgresProducts{DB:db,Policy:r,Vocabulary:vocabulary})
 aiOrigin:="";if cfg.AIDB!=nil{aiOrigin=cfg.AIOrigin}
 if err=handler.Configure(websearch.Options{Beta:cfg.Beta,Parallel:cfg.Concurrency,PortalOrigin:cfg.PortalOrigin,AIOrigin:aiOrigin,ChatOrigin:os.Getenv("AIONET_PUBLIC_CHAT_ORIGIN"),StatsToken:cfg.StatsToken});err!=nil{return err}
 // Explicit opt-in; rank mode requires independent operator confirmation.
 switch os.Getenv("AIONET_FEEDBACK_MODE"){
 case "", "off":
 case "observe":
  f:=search.NewFeedback(false);handler.SetFeedback(f);engine.SetFeedback(f)
 case "rank":
  if os.Getenv("AIONET_FEEDBACK_CONFIRM")!="REVIEWED_AGGREGATE_CLICK_CANARY"{return errors.New("feedback rank gate not confirmed")}
  f:=search.NewFeedback(true);handler.SetFeedback(f);engine.SetFeedback(f)
 default:return errors.New("invalid feedback mode")
 }
 // Do not open the listener before the first authoritative snapshot.
 if err=syncer.Step(ctx);err!=nil{return err}
 loop,err:=NewPublicationLoop(syncer);if err!=nil{return err}
 listener,err:=net.Listen("tcp",cfg.Listen);if err!=nil{return err};defer listener.Close()
 mux:=http.NewServeMux()
 mux.HandleFunc("/readyz",func(w http.ResponseWriter,req *http.Request){
  w.Header().Set("Cache-Control","no-store")
  if req.Method!=http.MethodGet{w.WriteHeader(405);return}
  if _,e:=r.Check(nil);e!=nil{w.WriteHeader(503);return}
  // This indicates policy readiness only, not a live index health probe.
  w.WriteHeader(204)
 })
 if cfg.BusinessDB!=nil{directory,e:=business.NewWebHandler(business.PublicSearcher{DB:cfg.BusinessDB},2);if e!=nil{return e};mux.Handle("/business",directory)}
 if cfg.AIDB!=nil{a,e:=ai.NewWeb(cfg.AIDB,ai.Service{Search:engine,Policy:r,Budget:ai.PostgresBudget{DB:cfg.AIDB},Provider:cfg.AIProvider},cfg.AIOrigin);if e!=nil{return e};mux.Handle("/workspace/ai",a)}
 var observer *wordstat.Observer
 if cfg.WordstatDB!=nil{ws:=wordstat.Store{DB:cfg.WordstatDB};observer=wordstat.NewObserver(ws.Observe);handler.SetObserver(observer.Observe);mux.Handle("/keystat",ws.Handler());mux.HandleFunc("/wordstat",func(w http.ResponseWriter,r *http.Request){if r.Method!="GET"||len(r.URL.RawQuery)>1024{w.WriteHeader(400);return};target:="/keystat";if r.URL.RawQuery!=""{target+="?"+r.URL.RawQuery};http.Redirect(w,r,target,303)})}
 if cfg.MapsDB!=nil{m,e:=maps.NewWeb(maps.Searcher{DB:cfg.MapsDB},cfg.MapsTiles,cfg.MapsAttribution);if e!=nil{return e};handler.EnableMaps();mux.Handle("/maps",m);mux.Handle("/assets/maps.js",m);mux.Handle("/assets/maps.css",m)}
 mux.Handle("/internal/search-stats",handler.StatsHandler())
 mux.Handle("/",handler)
 server:=&http.Server{Handler:projectstats.New("search").Wrap(websearch.EdgeGate(mux,cfg.Beta)),ReadHeaderTimeout:2*time.Second,ReadTimeout:5*time.Second,WriteTimeout:5*time.Second,IdleTimeout:30*time.Second,MaxHeaderBytes:16<<10}
 services:=[]func(context.Context)error{loop.Run,func(c context.Context)error{return tuning.Run(c,db)},func(c context.Context)error{return coverage.Run(c,db)},func(c context.Context)error{return counter.Run(c,db)},func(c context.Context)error{return vocabulary.Run(c,db,cfg.Lexicon)},func(c context.Context)error{return serve(c,server,listener)}}
 if observer!=nil{services=append(services,observer.Run)}
 if cfg.ReloadAuthority!=nil{services=append(services,func(c context.Context)error{return authority.RunRefresh(c,cfg.ReloadAuthority,func(failed bool){if failed{log.Print("SiteRank profile reload failed; neutral ranking")}else{log.Print("SiteRank profile loaded")}})})}
 return together(ctx,services...)
}

func serve(ctx context.Context,server *http.Server,listener net.Listener)error{
 done:=make(chan error,1)
 go func(){done<-server.Serve(listener)}()
 select{
 case err:=<-done:
  if errors.Is(err,http.ErrServerClosed)&&ctx.Err()!=nil{return nil}
  // A listener failure is not a clean shutdown. Close active connections
  // as well before returning to the group.
  return errors.Join(err,server.Close())
 case <-ctx.Done():
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second)
  err:=server.Shutdown(c);cancel()
  if err!=nil{err=errors.Join(err,server.Close())}
  e:=<-done
  if e!=nil&&!errors.Is(e,http.ErrServerClosed){err=errors.Join(err,e)}
  return err
 }
}
