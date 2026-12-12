// oly-service runs one explicitly selected private service role.
package main

import (
 "github.com/venomimonstro/Olya_poisk_new/internal/governor"
 "github.com/venomimonstro/Olya_poisk_new/internal/indexcontract"
 "context"
 "database/sql"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/ai"
 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetchrpc"
 "github.com/venomimonstro/Olya_poisk_new/internal/ingest"
 "github.com/venomimonstro/Olya_poisk_new/internal/prediction"
 "github.com/venomimonstro/Olya_poisk_new/internal/frontier"
 "github.com/venomimonstro/Olya_poisk_new/internal/indexwriter"
 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
 "github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
 "github.com/venomimonstro/Olya_poisk_new/internal/servicerun"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)

func run(ctx context.Context,args []string)error{
 if len(args)==0{return errors.New("usage: oly-service search|worker|crawl|api -config (or plan grant|revoke, siterank -dsn-file) /absolute/config.json")}
 mode:=args[0]
 if mode=="ai-admin"||mode=="wordstat-admin"{return runAIAdmin(ctx,mode,args[1:])}
 if mode=="billing"{return runBilling(ctx,args[1:])}
 if mode=="business"{return runBusiness(ctx,args[1:])}
 if mode=="api"{return runAPI(ctx,args[1:])}
 if mode=="plan"{return runPlan(ctx,args[1:])}
 if mode=="siterank"{return runSiteRank(ctx,args[1:])}
 if mode=="coverage"{return runCoverage(ctx,args[1:])}
 fs:=flag.NewFlagSet(mode,flag.ContinueOnError)
 config:=fs.String("config","","absolute service configuration path")
 profilePath:=fs.String("rank-profile","","optional private SiteRank profile (search only)")
 if e:=fs.Parse(args[1:]);e!=nil{return e}
 if fs.NArg()!=0{return errors.New("unexpected arguments")}
 if *profilePath!=""&&mode!="search"{return errors.New("rank profile only supported by search")}
 var authority *rankprofile.Profile
 var reloadAuthority func()(*rankprofile.Profile,error)
 if *profilePath!=""{p,err:=runtimecfg.ReadRankProfile(*profilePath);if err!=nil{return errors.New("SiteRank profile unavailable or invalid")};authority=p;reloadAuthority=func()(*rankprofile.Profile,error){return runtimecfg.ReadRankProfile(*profilePath)}}
 c,e:=runtimecfg.Load(*config,mode);if e!=nil{return e}
 if c.PredictionMode=="apply"&&os.Getenv("AIONET_PREDICTION_CONFIRM")!="REVIEWED_A1_BASELINE_AND_CANARY"{return errors.New("predictive apply gate not confirmed")}
 if c.SearchMode=="beta"&&os.Getenv("AIONET_SEARCH_CONFIRM")!="REVIEWED_PRIVATE_GATE_AND_TLS_BETA"{return errors.New("beta launch gate not confirmed")}
 dsn,e:=runtimecfg.ReadSecret(c.PostgresDSNFile);if e!=nil{return e}
 var password string
 if mode!="crawl"{password,e=runtimecfg.ReadSecret(c.IndexPasswordFile);if e!=nil{return e}}
 db,e:=runtimecfg.OpenDB(ctx,dsn,c.PostgresRole,mode=="search");if e!=nil{return e};defer db.Close()
 switch mode{
 case "search":
  statsToken:="";if c.SearchStatsTokenFile!=""{statsToken,e=runtimecfg.ReadSecret(c.SearchStatsTokenFile);if e!=nil{return e}}
  var linear *search.LinearModel
  if c.LinearModelFile!=""{if os.Getenv("AIONET_LTR_CONFIRM")!="REVIEWED_INDEPENDENT_HOLDOUT_AND_PRIVATE_CANARY"{return errors.New("LTR confirmation required")};raw,err:=runtimecfg.ReadLanguageFile(c.LinearModelFile);if err!=nil{return err};linear,err=search.ParseLinearModel(raw);if err!=nil{return err}}
  var lex *search.Lexicon
  if c.LanguageFile!=""{raw,err:=runtimecfg.ReadLanguageFile(c.LanguageFile);if err!=nil{return err};lex,err=search.ParseLexicon(raw);if err!=nil{return errors.New("invalid language lexicon")}}
  var aiDB,wordDB *sql.DB;var provider ai.Provider
  if c.AIDSNFile!=""{d,err:=runtimecfg.ReadSecret(c.AIDSNFile);if err!=nil{return err};aiDB,err=runtimecfg.OpenDB(ctx,d,"oly_ai_runtime",false);if err!=nil{return err};defer aiDB.Close();aiDB.SetMaxOpenConns(3);aiDB.SetMaxIdleConns(1);key,err:=runtimecfg.ReadSecret(c.AIKeyFile);if err!=nil{return err};provider,err=ai.NewPolzaProxy(key,c.AIModel,c.AIProxy);if err!=nil{return err}}
  if c.WordstatDSNFile!=""{d,err:=runtimecfg.ReadSecret(c.WordstatDSNFile);if err!=nil{return err};wordDB,err=runtimecfg.OpenDB(ctx,d,"oly_wordstat_runtime",false);if err!=nil{return err};defer wordDB.Close();wordDB.SetMaxOpenConns(2);wordDB.SetMaxIdleConns(1)}
  var mapsDB *sql.DB
  if c.MapsDSNFile!=""{d,err:=runtimecfg.ReadSecret(c.MapsDSNFile);if err!=nil{return err};mapsDB,err=runtimecfg.OpenDB(ctx,d,"oly_maps_reader",true);if err!=nil{return err};defer mapsDB.Close();mapsDB.SetMaxOpenConns(2);mapsDB.SetMaxIdleConns(1)}
  var businessDB *sql.DB
  if c.BusinessDSNFile!=""{d,err:=runtimecfg.ReadSecret(c.BusinessDSNFile);if err!=nil{return err};businessDB,err=runtimecfg.OpenDB(ctx,d,"oly_business_public",true);if err!=nil{return err};defer businessDB.Close();businessDB.SetMaxOpenConns(2);businessDB.SetMaxIdleConns(1)}
  e=servicerun.RunSearch(ctx,db,servicerun.SearchConfig{Listen:c.Listen,IndexEndpoint:c.IndexEndpoint,IndexUser:c.IndexUser,IndexPassword:password,RegistryLimit:c.RegistryLimit,Concurrency:c.Concurrency,Authority:authority,ReloadAuthority:reloadAuthority,BusinessDB:businessDB,AIDB:aiDB,AIProvider:provider,AIOrigin:c.AIOrigin,WordstatDB:wordDB,MapsDB:mapsDB,MapsTiles:c.MapsTiles,MapsAttribution:c.MapsAttribution,Lexicon:lex,Linear:linear,QualityRerank:c.QualityRerank,Beta:c.SearchMode=="beta",PortalOrigin:c.PortalOrigin,StatsToken:statsToken})
 case "worker":
  codec,err:=contentcodec.New(c.CompressionLevel);if err!=nil{return err}
  index,err:=indexwriter.NewManticore(c.IndexEndpoint,c.IndexUser,password);if err!=nil{return err}
  if err=indexcontract.RequireServing(indexcontract.ManticoreV1(),index.Capabilities());err!=nil{return err}
  w:=indexwriter.Worker{Queue:indexwriter.Postgres{DB:db},Index:index,Codec:codec}
  var maintenance servicerun.Frontier=frontier.Store{DB:db}
  if c.FrontierRefreshBatch>0{if os.Getenv("AIONET_FRONTIER_CONFIRM")!="REVIEWED_A1_BASELINE_AND_FRONTIER_CANARY"{return errors.New("frontier experiment not confirmed")};maintenance=frontier.BatchStore{Store:frontier.Store{DB:db},Limit:c.FrontierRefreshBatch}}
  g,err:=resourceGovernor(c,1);if err!=nil{return err}
  loops,err:=servicerun.NewDataLoopsGoverned(maintenance,w,g);if err!=nil{return err}
  e=loops.Run(ctx)
 case "crawl":
  // Keep a few TLS connections warm without growing the existing eight-connection cap.
  db.SetMaxIdleConns(4)
  codec,err:=contentcodec.New(c.CompressionLevel);if err!=nil{return err}
  token,err:=runtimecfg.ReadSecret(c.FetchTokenFile);if err!=nil{return err}
  remote,err:=fetchrpc.NewRemote(c.FetchSocket,token);if err!=nil{return err}
  if (c.FrontierCoalesce||c.FrontierBatchDiscovery)&&os.Getenv("AIONET_FRONTIER_CONFIRM")!="REVIEWED_A1_BASELINE_AND_FRONTIER_CANARY"{return errors.New("frontier experiment not confirmed")}
  queue:=frontier.Store{DB:db,BatchDiscovery:c.FrontierBatchDiscovery}
  var claimant servicerun.Claimant=queue
  if c.FrontierCoalesce{coalesced,err:=frontier.NewClaimStore(queue);if err!=nil{return err};claimant=coalesced}
  runner,err:=crawlrun.NewDelegated(queue,remote);if err!=nil{return err}
  opts:=ingest.PredictionOptions{Mode:prediction.Mode(c.PredictionMode)}
  if c.PredictionDemandFile!=""{raw,err:=runtimecfg.ReadLanguageFile(c.PredictionDemandFile);if err!=nil{return err};opts.Demand,err=prediction.ParseDemand(raw,time.Now());if err!=nil{return errors.New("invalid reviewed prediction demand file")}}
  processor:=ingest.Processor{Store:ingest.Store{DB:db,Codec:codec,Prediction:opts},Policy:ingest.OriginApproval{DB:db}}
  g,err:=resourceGovernor(c,c.Concurrency);if err!=nil{return err}
  if os.Getenv("AIONET_RU_AUTOPROBE")=="REVIEWED_D2_CANARY"{
   probeCtx,stop:=context.WithCancel(ctx);done:=make(chan struct{})
   workers:=1
   if os.Getenv("AIONET_RU_PROBE_SCALE")=="REVIEWED_4_PROBES"{workers=4}
   if os.Getenv("AIONET_RU_PROBE_SCALE")=="REVIEWED_6_PROBES"{workers=6}
   if os.Getenv("AIONET_RU_PROBE_SCALE")=="REVIEWED_8_PROBES"{workers=8}
   go func(){defer close(done);finished:=make(chan struct{},workers)
    for i:=0;i<workers;i++{go func(){defer func(){finished<-struct{}{}}();(discovery.Probe{DB:db,Remote:remote}).Run(probeCtx)}()}
    for i:=0;i<workers;i++{<-finished}
   }()
   defer func(){stop();<-done}()
  }
  e=servicerun.RunCrawlersGoverned(ctx,c.Concurrency,claimant,runner,processor,c.AdaptiveCrawl,g)
 }
 // Driver/server errors can include internal URLs or query details.
 if e!=nil{return errors.New("service stopped with an error; inspect protected diagnostics")}
 return nil
}
func main(){
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 if e:=run(ctx,os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}
}

func resourceGovernor(c runtimecfg.Config,maximum int)(*governor.Controller,error){
 if c.GovernorMode==""{return nil,nil}
 if os.Getenv("AIONET_GOVERNOR_CONFIRM")!="REVIEWED_A1_BASELINE_AND_RESOURCE_CANARY"{return nil,errors.New("resource governor confirmation required")}
 token,e:=runtimecfg.ReadSecret(c.GovernorStatsTokenFile);if e!=nil{return nil,e}
 sampler,e:=governor.NewSampler(c.GovernorSearchAddress,token,c.GovernorDiskPaths);if e!=nil{return nil,e}
 g,e:=governor.New(sampler,maximum,c.GovernorMode=="apply");if e!=nil{return nil,e};g.SetOverrideFile(c.GovernorOverrideFile);return g,nil
}
