package main

import (
 "bufio"
 "bytes"
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "math"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "sort"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)

const maxReply = 8 << 20

type doc struct {
 ID int64 `json:"id"`
 Title string `json:"title"`
 Body string `json:"body"`
}
type judgment struct {
 Query string `json:"query"`
 Grades map[int64]int `json:"grades"`
}
type client struct {
 base string
 user string
 password string
 http *http.Client
}
func newClient(raw,user,password string) (*client,error) {
 u,err:=url.Parse(raw)
 if err!=nil || u.Scheme!="http" || u.User!=nil || u.RawQuery!="" || u.Fragment!="" || (u.Path!="" && u.Path!="/") { return nil,errors.New("lab endpoint must be a local HTTP origin") }
 ip:=net.ParseIP(u.Hostname())
 if ip==nil || !ip.IsLoopback() || u.Port()=="" { return nil,errors.New("lab requires literal loopback IP and port") }
 transport:=&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:2*time.Second}).DialContext,MaxIdleConns:4,MaxIdleConnsPerHost:4,ResponseHeaderTimeout:5*time.Second,MaxResponseHeaderBytes:64<<10}
 return &client{base:strings.TrimRight(raw,"/"),user:user,password:password,http:&http.Client{Transport:transport,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func (c *client) post(ctx context.Context,path,kind string, body []byte,out any) error {
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,c.base+path,bytes.NewReader(body)); if err!=nil{return err}
 req.Header.Set("Content-Type",kind)
 if c.user!="" { req.SetBasicAuth(c.user,c.password) }
 resp,err:=c.http.Do(req); if err!=nil{return err}; defer resp.Body.Close()
 if resp.StatusCode<200 || resp.StatusCode>=300{return fmt.Errorf("engine HTTP %d on %s",resp.StatusCode,path)}
 b,err:=io.ReadAll(io.LimitReader(resp.Body,maxReply+1));if err!=nil{return err}
 if len(b)>maxReply{return errors.New("engine response too large")}
 if err=json.Unmarshal(b,out);err!=nil{return fmt.Errorf("invalid engine JSON: %w",err)}
 return nil
}
func (c *client) sql(ctx context.Context,query string) error {
 var r []struct{Error string `json:"error"`}
 err:=c.post(ctx,"/sql?mode=raw","application/x-www-form-urlencoded",[]byte(url.Values{"query":{query}}.Encode()),&r)
 if err!=nil{return err}; if len(r)==0{return errors.New("empty SQL response")}
 for _,x:=range r { if x.Error!="" {return errors.New("engine rejected SQL: "+x.Error)} };return nil
}
func (c *client) bulk(ctx context.Context,table string,ds []doc) error {
 var buf bytes.Buffer; enc:=json.NewEncoder(&buf)
 for _,d:=range ds { if err:=enc.Encode(map[string]any{"replace":map[string]any{"table":table,"id":d.ID,"doc":map[string]string{"title":d.Title,"body":d.Body}}});err!=nil{return err} }
 var r struct{
  Errors bool `json:"errors"`
  Error json.RawMessage `json:"error"`
  Items []map[string]struct{Status int `json:"status"`;Error json.RawMessage `json:"error"`} `json:"items"`
 }
 if err:=c.post(ctx,"/bulk","application/x-ndjson",buf.Bytes(),&r);err!=nil{return err}
 if r.Errors || badJSONError(r.Error) || len(r.Items)!=len(ds){return errors.New("bulk failed or incomplete")}
 for _,item:=range r.Items { x,ok:=item["replace"];if !ok || x.Status<200 || x.Status>=300 || badJSONError(x.Error){return errors.New("bulk item failed")} };return nil
}
func badJSONError(x json.RawMessage) bool {s:=strings.TrimSpace(string(x));return s!="" && s!="null" && s!="\"\"" && s!="false"}
func normalize(s string)(string,error){
 if !utf8.ValidString(s)||len(s)>1024{return "",errors.New("invalid or oversized query")}
 words:=strings.FieldsFunc(strings.ToLower(s),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)})
 if len(words)==0||len(words)>24{return "",errors.New("invalid query token count")}
 for _,w:=range words {if utf8.RuneCountInString(w)>64{return "",errors.New("oversized term")}}
 return strings.Join(words," "),nil
}
func (c *client) search(ctx context.Context,table,q string)([]int64,error){
 q,err:=normalize(q);if err!=nil{return nil,err}
 body,err:=json.Marshal(map[string]any{"table":table,"limit":100,"_source":false,"query":map[string]any{"match":map[string]any{"title,body":map[string]string{"query":q,"operator":"and"}}},"options":map[string]any{"max_query_time":500,"field_weights":map[string]int{"title":10,"body":2}}});if err!=nil{return nil,err}
 var r struct{Error json.RawMessage `json:"error"`;TimedOut bool `json:"timed_out"`;Hits *struct{Hits []struct{ID int64 `json:"_id"`} `json:"hits"`} `json:"hits"`}
 if err=c.post(ctx,"/search","application/json",body,&r);err!=nil{return nil,err}
 if badJSONError(r.Error)||r.TimedOut||r.Hits==nil{return nil,errors.New("search failed, incomplete or timed out")}
 ids:=make([]int64,0,len(r.Hits.Hits));for _,h:=range r.Hits.Hits{if h.ID<=0{return nil,errors.New("invalid hit id")};ids=append(ids,h.ID)};return ids,nil
}
func readLines[T any](path string,max int,fn func(T)error) error {
 f,err:=os.Open(path);if err!=nil{return err};defer f.Close()
 sc:=bufio.NewScanner(f);sc.Buffer(make([]byte,64<<10),1<<20);n:=0
 for sc.Scan(){n++;if n>max{return errors.New("input row limit exceeded")};var v T
 if err:=json.Unmarshal(sc.Bytes(),&v);err!=nil{return fmt.Errorf("line %d: %w",n,err)}
 if err:=fn(v);err!=nil{return fmt.Errorf("line %d: %w",n,err)}}
 return sc.Err()
}
func metrics(ids []int64,grades map[int64]int)(ndcg,recall float64){
 ideal:=make([]int,0,len(grades));positives:=0
 for _,g:=range grades{ideal=append(ideal,g);if g>0{positives++}}
 sort.Sort(sort.Reverse(sort.IntSlice(ideal)))
 dcg,idcg:=0.0,0.0;found:=0;seen:=map[int64]bool{}
 for i,g:=range ideal{if i>=10{break};idcg+=(math.Pow(2,float64(g))-1)/math.Log2(float64(i+2))}
 for i,id:=range ids{if i>=100{break};if seen[id]{continue};seen[id]=true;g:=grades[id];if g>0{found++};if i<10{dcg+=(math.Pow(2,float64(g))-1)/math.Log2(float64(i+2))}}
 if idcg>0{ndcg=dcg/idcg};if positives>0{recall=float64(found)/float64(positives)};return
}
func pct(xs []float64,p float64)float64{if len(xs)==0{return 0};sort.Float64s(xs);return xs[int(math.Ceil(float64(len(xs))*p))-1]}
func run(ctx context.Context,c *client,corpus,queries,morph string,repeat int) (retErr error){
 if morph!="lemmatize_ru"&&morph!="lemmatize_ru_all"&&morph!="none"{return errors.New("unsupported morphology profile")}
 if repeat<1||repeat>100{return errors.New("repeat must be 1..100")}
 var nonce [8]byte;if _,err:=rand.Read(nonce[:]);err!=nil{return err}
 table:="oly_lab_"+hex.EncodeToString(nonce[:])
 schema:="CREATE TABLE "+table+" (title text, body text indexed) index_field_lengths='1' rt_mem_limit='128M'"
 if morph!="none"{schema+=" morphology='"+morph+"' index_exact_words='1'"}
 if err:=c.sql(ctx,schema);err!=nil{return err}
 defer func(){dctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel();if err:=c.sql(dctx,"DROP TABLE "+table);err!=nil{retErr=errors.Join(retErr,fmt.Errorf("cleanup %s: %w",table,err))}}()
 start:=time.Now();seen:=map[int64]bool{};batch:=make([]doc,0,100);batchBytes:=0
 flush:=func()error{if len(batch)==0{return nil};if err:=c.bulk(ctx,table,batch);err!=nil{return err};batch=batch[:0];batchBytes=0;return nil}
 err:=readLines(corpus,1000000,func(d doc)error{
  if d.ID<=0||seen[d.ID]||len(d.Title)>8192||len(d.Body)>128<<10||strings.TrimSpace(d.Title+d.Body)==""{return errors.New("invalid/duplicate document")}
  seen[d.ID]=true;size:=len(d.Title)+len(d.Body)
  if len(batch)>=100||batchBytes+size>512<<10{if err:=flush();err!=nil{return err}}
  batch=append(batch,d);batchBytes+=size;return nil
 });if err!=nil{return err};if len(seen)==0{return errors.New("empty corpus")};if err=flush();err!=nil{return err}
 ingest:=time.Since(start).Seconds()
 var times []float64;var ndcg,recall float64;okCount,failed,judged,queryCount:=0,0,0,0
 err=readLines(queries,10000,func(j judgment)error{
  if _,err:=normalize(j.Query);err!=nil{return err};positive:=false
  for id,g:=range j.Grades{if !seen[id]||g<0||g>3{return errors.New("invalid qrel")};positive=positive||g>0}
  queryCount++
  for i:=0;i<repeat;i++{
   if err:=ctx.Err();err!=nil{return err}
   begun:=time.Now();qctx,cancel:=context.WithTimeout(ctx,2*time.Second);ids,err:=c.search(qctx,table,j.Query);cancel()
   if err!=nil{failed++;continue}
   times=append(times,float64(time.Since(begun))/float64(time.Millisecond));okCount++
   if i==0&&positive{n,r:=metrics(ids,j.Grades);ndcg+=n;recall+=r;judged++}
  };return nil
 });if err!=nil{return err};if queryCount==0{return errors.New("empty queries")}
 report:=map[string]any{"profile":morph,"documents":len(seen),"ingest_seconds":ingest,"queries":queryCount,"success":okCount,"failed":failed,"judged_successful_first_pass":judged}
 if okCount>0{report["p50_ms"]=pct(times,.5);report["p95_ms"]=pct(times,.95);report["p99_ms"]=pct(times,.99)}
 if judged>0{report["ndcg_at_10"]=ndcg/float64(judged);report["pooled_recall_at_100"]=recall/float64(judged)}
 enc:=json.NewEncoder(os.Stdout);enc.SetIndent("","  ");if err=enc.Encode(report);err!=nil{return err}
 if failed>0{return errors.New("search failures in benchmark")};return nil
}
func main(){
 qualityPools:=flag.String("quality-pools","","offline paired judged candidate JSONL")
 linearPools:=flag.String("ltr-pools","","development then holdout fixed candidate JSONL")
 shardPlan:=flag.String("shard-plan","","offline shard layout movement JSON")
 replayPath:=flag.String("predictive-replay","","offline dense daily revision trace JSONL")
 replayBudget:=flag.Int("replay-budget",10,"maximum page observations per simulated day")
 endpoint:=flag.String("endpoint","http://127.0.0.1:9308","isolated local Manticore HTTP origin")
 corpus:=flag.String("corpus","lab/fixtures/corpus.jsonl","document JSONL")
 queries:=flag.String("queries","lab/fixtures/queries.jsonl","query judgments JSONL")
 morph:=flag.String("morphology","lemmatize_ru","none, lemmatize_ru or lemmatize_ru_all")
 repeat:=flag.Int("repeat",1,"repetitions per query")
 flag.Parse()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt);defer stop()
 modes:=0;for _,v:=range []string{*qualityPools,*linearPools,*shardPlan,*replayPath}{if v!=""{modes++}};if modes>1{fmt.Fprintln(os.Stderr,"select one offline mode");os.Exit(1)}
 if *linearPools!=""{if err:=linearLab(ctx,*linearPools);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return}
 if *shardPlan!=""{if err:=planShards(*shardPlan);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return}
 if *replayPath!=""{if *qualityPools!=""{fmt.Fprintln(os.Stderr,"select one offline mode");os.Exit(1)};if err:=predictiveReplay(ctx,*replayPath,*replayBudget);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return}
 if *qualityPools!=""{if err:=qualityLab(ctx,*qualityPools);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return}
 c,err:=newClient(*endpoint,os.Getenv("OLY_LAB_USER"),os.Getenv("OLY_LAB_PASSWORD"))
 if err==nil{err=run(ctx,c,*corpus,*queries,*morph,*repeat);c.http.CloseIdleConnections()}
 if err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
