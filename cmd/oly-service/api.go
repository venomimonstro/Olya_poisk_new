package main

import(
 "context"
 "errors"
 "flag"

 "github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
 "github.com/venomimonstro/Olya_poisk_new/internal/servicerun"
)
func runAPI(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("api",flag.ContinueOnError);path:=fs.String("config","","absolute configuration path")
 if e:=fs.Parse(args);e!=nil{return e};if fs.NArg()!=0{return errors.New("unexpected arguments")}
 c,e:=runtimecfg.LoadAPI(*path);if e!=nil{return e}
 authDSN,e:=runtimecfg.ReadSecret(c.AccessDSNFile);if e!=nil{return e}
 searchDSN,e:=runtimecfg.ReadSecret(c.SearchDSNFile);if e!=nil{return e}
 businessDSN,e:=runtimecfg.ReadSecret(c.BusinessDSNFile);if e!=nil{return e}
 pass,e:=runtimecfg.ReadSecret(c.IndexPasswordFile);if e!=nil{return e}
 auth,e:=runtimecfg.OpenDB(ctx,authDSN,"oly_api",false);if e!=nil{return e};defer auth.Close();auth.SetMaxOpenConns(4)
 read,e:=runtimecfg.OpenDB(ctx,searchDSN,"oly_api_search",true);if e!=nil{return e};defer read.Close();read.SetMaxOpenConns(2)
 businessDB,e:=runtimecfg.OpenDB(ctx,businessDSN,"oly_business_reader",true);if e!=nil{return e};defer businessDB.Close();businessDB.SetMaxOpenConns(2)
 e=servicerun.RunAPI(ctx,auth,read,businessDB,servicerun.SearchConfig{Listen:c.Listen,IndexEndpoint:c.IndexEndpoint,IndexUser:c.IndexUser,IndexPassword:pass,RegistryLimit:c.RegistryLimit,Concurrency:c.Parallel,GrowthOrigin:c.GrowthOrigin})
 if e!=nil{return errors.New("API service failed; inspect protected diagnostics")};return nil
}
