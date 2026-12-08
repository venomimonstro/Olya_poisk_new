// Package runtimecfg loads service configuration without printing secrets.
package runtimecfg

import (
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/url"
 "os"
 "strings"
)

type Config struct {
 Listen string `json:"listen"`
 LanguageFile string `json:"language_file"`
 SearchMode string `json:"search_mode"`
 PortalOrigin string `json:"portal_origin"`
 SearchStatsTokenFile string `json:"search_stats_token_file"`
 QualityRerank bool `json:"quality_rerank"`
 LinearModelFile string `json:"linear_model_file"`
 IndexEndpoint string `json:"index_endpoint"`
 IndexUser string `json:"index_user"`
 IndexPasswordFile string `json:"index_password_file"`
 AIDSNFile string `json:"ai_dsn_file"`
 AIKeyFile string `json:"ai_key_file"`
 AIModel string `json:"ai_model"`
 AIOrigin string `json:"ai_origin"`
 AIProxy string `json:"ai_proxy"`
 WordstatDSNFile string `json:"wordstat_dsn_file"`
 MapsDSNFile string `json:"maps_dsn_file"`
 MapsTiles bool `json:"maps_tiles"`
 MapsAttribution string `json:"maps_attribution"`
 BusinessDSNFile string `json:"business_dsn_file"`
 PostgresDSNFile string `json:"postgres_dsn_file"`
 PostgresRole string `json:"postgres_role"`
 RegistryLimit int `json:"registry_limit"`
 Concurrency int `json:"concurrency"`
 CompressionLevel int `json:"compression_level"`
 GovernorMode string `json:"governor_mode"`
 GovernorSearchAddress string `json:"governor_search_address"`
 GovernorStatsTokenFile string `json:"governor_stats_token_file"`
 GovernorOverrideFile string `json:"governor_override_file"`
 GovernorDiskPaths []string `json:"governor_disk_paths"`
 AdaptiveCrawl bool `json:"adaptive_crawl"`
 FrontierCoalesce bool `json:"frontier_coalesce"`
 FrontierBatchDiscovery bool `json:"frontier_batch_discovery"`
 FrontierRefreshBatch int `json:"frontier_refresh_batch"`
 PredictionMode string `json:"prediction_mode"`
 PredictionDemandFile string `json:"prediction_demand_file"`
 FetchSocket string `json:"fetch_socket"`
 FetchTokenFile string `json:"fetch_token_file"`
}

func readFile(path string,limit int64,secret bool)([]byte,error){
 if path==""||!strings.HasPrefix(path,"/"){return nil,errors.New("absolute configuration path required")}
 // Open only regular files in an operator-managed directory. Secret files
 // must not be writable by group or accessible to other users.
 before,e:=os.Lstat(path)
 if e!=nil||!before.Mode().IsRegular(){return nil,errors.New("configuration file unavailable")}
 f,e:=os.Open(path);if e!=nil{return nil,errors.New("configuration file unavailable")};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||!os.SameFile(before,st){return nil,errors.New("configuration file changed")}
 if st.Mode().Perm()&0022!=0||secret&&st.Mode().Perm()&0007!=0{return nil,errors.New("unsafe configuration file permissions")}
 b,e:=io.ReadAll(io.LimitReader(f,limit+1))
 if e!=nil||int64(len(b))>limit{return nil,errors.New("configuration file size invalid")}
 return b,nil
}
func Load(path,mode string)(Config,error){
 var c Config
 raw,e:=readFile(path,16384,false);if e!=nil{return c,e}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 if e=d.Decode(&c);e!=nil{return Config{},errors.New("invalid service configuration")}
 var extra any;if d.Decode(&extra)!=io.EOF{return Config{},errors.New("trailing configuration data")}
 if e=c.Validate(mode);e!=nil{return Config{},e};return c,nil
}
func(c Config)Validate(mode string)error{
 if c.PostgresRole==""||c.PostgresDSNFile==""||c.PostgresRole=="postgres"{return errors.New("dedicated PostgreSQL identity required")}
 if mode!="search"&&(c.SearchMode!=""||c.PortalOrigin!=""||c.SearchStatsTokenFile!=""){return errors.New("search UI configuration only supported by search")}
 if c.SearchMode!=""&&c.SearchMode!="private"&&c.SearchMode!="beta"{return errors.New("invalid search launch mode")}
 if c.LinearModelFile!=""&&(mode!="search"||c.SearchMode=="beta"||!c.QualityRerank||!strings.HasPrefix(c.LinearModelFile,"/")){return errors.New("linear ranker requires private quality profile")}
 if mode!="search"&&(c.LanguageFile!=""||c.QualityRerank){return errors.New("language file only supported by search")}
 if mode!="search"&&(c.AIDSNFile!=""||c.AIKeyFile!=""||c.AIModel!=""||c.AIOrigin!=""||c.AIProxy!=""||c.WordstatDSNFile!=""){return errors.New("AI/Wordstat only supported by search")}
 if c.AIDSNFile==""&&(c.AIKeyFile!=""||c.AIModel!=""||c.AIOrigin!=""||c.AIProxy!="")||c.AIDSNFile!=""&&(c.AIKeyFile==""||c.AIModel==""||c.AIOrigin==""||c.AIProxy==""){return errors.New("incomplete AI configuration")}
 if mode!="search"&&(c.MapsDSNFile!=""||c.MapsTiles||c.MapsAttribution!=""){return errors.New("maps only supported by search")}
 if c.MapsDSNFile==""&&(c.MapsTiles||c.MapsAttribution!="")||c.MapsTiles&&strings.TrimSpace(c.MapsAttribution)==""||!c.MapsTiles&&c.MapsAttribution!=""{return errors.New("invalid maps tile configuration")}
 if mode!="search"&&c.BusinessDSNFile!=""{return errors.New("business directory only supported by search")}
 if c.PredictionMode!=""&&c.PredictionMode!="shadow"&&c.PredictionMode!="apply"||c.PredictionDemandFile!=""&&c.PredictionMode==""||mode!="crawl"&&(c.PredictionMode!=""||c.PredictionDemandFile!=""){return errors.New("invalid predictive crawl profile")}
 if mode!="crawl"&&(c.FrontierCoalesce||c.FrontierBatchDiscovery)||mode!="worker"&&c.FrontierRefreshBatch!=0||c.FrontierRefreshBatch<0||c.FrontierRefreshBatch>16{return errors.New("invalid frontier experiment profile")}
 if c.GovernorMode!=""&&c.GovernorMode!="shadow"&&c.GovernorMode!="apply"||c.GovernorMode!=""&&mode!="crawl"&&mode!="worker"{return errors.New("invalid governor mode")}
 if c.GovernorOverrideFile!=""&&!strings.HasPrefix(c.GovernorOverrideFile,"/"){return errors.New("invalid governor override path")}
 if c.GovernorMode==""&&(c.GovernorOverrideFile!=""||c.GovernorSearchAddress!=""||c.GovernorStatsTokenFile!=""||len(c.GovernorDiskPaths)>0)||c.GovernorMode!=""&&(c.GovernorSearchAddress==""||!strings.HasPrefix(c.GovernorStatsTokenFile,"/")||len(c.GovernorDiskPaths)<1||len(c.GovernorDiskPaths)>4){return errors.New("invalid governor telemetry profile")}
 if mode!="crawl"&&c.AdaptiveCrawl{return errors.New("adaptive crawl only supported by crawl")}
 if mode=="crawl"{
  if c.Listen!=""||c.IndexEndpoint!=""||c.IndexUser!=""||c.IndexPasswordFile!=""||!strings.HasPrefix(c.FetchSocket,"/")||len(c.FetchSocket)>100||c.FetchTokenFile==""||c.Concurrency<1||c.Concurrency>8||c.CompressionLevel!=1&&c.CompressionLevel!=3&&c.CompressionLevel!=6{return errors.New("invalid crawl configuration")}
  return nil
 }
 if c.IndexUser==""||c.IndexPasswordFile==""||c.IndexUser=="root"||c.FetchSocket!=""||c.FetchTokenFile!=""{return errors.New("dedicated index identity required")}
 u,e:=url.Parse(c.IndexEndpoint)
 if e!=nil||u.Scheme!="http"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.ForceQuery||(u.Path!=""&&u.Path!="/")||u.Port()==""{return errors.New("invalid index endpoint")}
 if ip:=net.ParseIP(u.Hostname());ip==nil||!ip.IsLoopback(){return errors.New("index endpoint must be loopback")}
 switch mode{
 case "search":
  host,port,e:=net.SplitHostPort(c.Listen);ip:=net.ParseIP(host)
  if e!=nil||port==""||port=="0"||ip==nil||!ip.IsLoopback()||c.RegistryLimit<1||c.RegistryLimit>3000000||c.Concurrency<1||c.Concurrency>32{return errors.New("invalid search configuration")}
 case "worker":
  if c.Listen!=""||c.CompressionLevel!=1&&c.CompressionLevel!=3&&c.CompressionLevel!=6{return errors.New("invalid worker configuration")}
 default:return errors.New("unknown service mode")
 }
 return nil
}
func ReadSecret(path string)(string,error){
 raw,e:=readFile(path,8192,true);if e!=nil{return "",e}
 s:=strings.TrimSuffix(strings.TrimSuffix(string(raw),"\n"),"\r")
 if s==""||strings.ContainsAny(s,"\x00\r\n"){return "",errors.New("invalid secret file")}
 return s,nil
}

// ReadLanguageFile loads a bounded operator-managed lexicon, not a secret.
func ReadLanguageFile(path string)(string,error){b,e:=readFile(path,256<<10,false);return string(b),e}
