package discovery

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "log"
 "net/url"
 "strings"
 "time"
 "unicode"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/htmltext"
)

type ProbeRemote interface{Fetch(context.Context,string,fetch.Kind)(fetch.Result,error)}
type Probe struct{DB *sql.DB;Remote ProbeRemote}
var errProbeBudget=errors.New("probe budget")
func probeSleep(ctx context.Context,d time.Duration)error{
 t:=time.NewTimer(d);defer t.Stop()
 select{case <-ctx.Done():return ctx.Err();case <-t.C:return nil}
}
func(p Probe) reserve(ctx context.Context,host,token string,phase int)error{
 for i:=0;i<12;i++{
  var v int
  if e:=p.DB.QueryRowContext(ctx,"SELECT crawl.reserve_ru_probe($1,$2,$3)",host,token,phase).Scan(&v);e!=nil{return e}
  if v==0{return nil};if v==-2{return errProbeBudget};if v<1||v>5000{return errors.New("probe permit rejected")}
  if e:=probeSleep(ctx,time.Duration(v)*time.Millisecond);e!=nil{return e}
 }
 return errProbeBudget
}
// Only the trusted crawl coordinator runs this loop. The isolated fetch
// service still enforces exact URLs, public DNS, bounded responses and no redirects.
func(p Probe) Run(ctx context.Context){
 if p.DB==nil||p.Remote==nil{return}
 delay:=20*time.Second
 for{
  if e:=probeSleep(ctx,delay);e!=nil{return}
  worked,e:=p.step(ctx)
  delay=20*time.Second
  if e!=nil&&ctx.Err()==nil{log.Print("discovery probe failed; lease expires safely");delay=time.Minute
  }else if worked{delay=500*time.Millisecond}
 }
}
func(p Probe) Step(ctx context.Context)error{_,e:=p.step(ctx);return e}
func(p Probe) step(ctx context.Context)(bool,error){
 var raw [16]byte;if _,e:=rand.Read(raw[:]);e!=nil{return false,e};token:=hex.EncodeToString(raw[:])
 var host,origin string
 e:=p.DB.QueryRowContext(ctx,"SELECT host,origin FROM crawl.claim_ru_probe($1)",token).Scan(&host,&origin)
 if errors.Is(e,sql.ErrNoRows){return false,nil};if e!=nil{return false,e}
 work,cancel:=context.WithTimeout(ctx,75*time.Second);defer cancel()
 reason,h1,h2,delay:=p.inspect(work,host,origin,token)
 finish,stop:=context.WithTimeout(ctx,5*time.Second);defer stop()
 var state string
 if e=p.DB.QueryRowContext(finish,"SELECT crawl.finish_ru_probe($1,$2,$3,$4,$5,$6)",host,token,reason,h1,h2,int(delay/time.Second)).Scan(&state);e!=nil{return true,e}
 log.Printf("discovery probe state=%s reason=%s",state,reason)
 return true,nil
}
func(p Probe) inspect(ctx context.Context,host,origin,token string)(string,[]byte,[]byte,time.Duration){
 home:=origin+"/"
 fail:=func(reason string,delay time.Duration)(string,[]byte,[]byte,time.Duration){return reason,nil,nil,delay}
 get:=func(phase int,target string,kind fetch.Kind)(fetch.Result,error){
  if e:=p.reserve(ctx,host,token,phase);e!=nil{return fetch.Result{},e}
  return p.Remote.Fetch(ctx,target,kind)
 }
 failure:=func(e error)string{if errors.Is(e,errProbeBudget){return "budget"};return "network"}
 rob,e:=get(1,origin+"/robots.txt",fetch.Robots);if e!=nil{return fail(failure(e),0)}
 if rob.URL!=origin+"/robots.txt"{return fail("robots_unavailable",0)}
 var rules *crawlpolicy.Robots
 switch crawlpolicy.RobotsHTTP(rob.Status){
 case crawlpolicy.RobotsParse:rules,e=crawlpolicy.ParseRobots(rob.Body,"OLYBot")
 case crawlpolicy.RobotsAbsent:rules,e=crawlpolicy.ParseRobots(nil,"OLYBot")
 default:return fail("robots_unavailable",crawlpolicy.OriginBackoff(rob.Status,true,rob.Header,time.Now()))
 }
 if e!=nil{return fail("robots_unavailable",0)}
 allowed:=func(raw string)bool{u,e:=url.Parse(raw);if e!=nil{return false};ok,e:=rules.Allowed(u);return e==nil&&ok}
 if !allowed(home){return fail("robots_denied",0)}
 gap:=rules.CrawlDelay;if gap<time.Second{gap=time.Second};if gap>10*time.Second{return fail("robots_unavailable",gap)}
 if e=probeSleep(ctx,gap);e!=nil{return fail("network",0)}
 first,e:=get(2,home,fetch.Page);if e!=nil{return fail(failure(e),0)}
 a,links,reason:=probeContent(first,home,100)
 if reason!=""{return fail(reason,crawlpolicy.OriginBackoff(first.Status,false,first.Header,time.Now()))}
 inner:=""
 for _,v:=range Select(home,links){u,e:=url.Parse(v);if e==nil&&ContentPriority(u)>=0&&allowed(v){inner=v;break}}
 if inner==""{return fail("no_inner_page",0)}
 if e=probeSleep(ctx,gap);e!=nil{return fail("network",0)}
 second,e:=get(3,inner,fetch.Page);if e!=nil{return fail(failure(e),0)}
 z,_,reason:=probeContent(second,inner,80)
 if reason!=""{return fail(reason,crawlpolicy.OriginBackoff(second.Status,false,second.Header,time.Now()))}
 if document.NearCandidate(a,z){return fail("duplicate_content",0)}
 return "pass",a.ContentHash[:],z.ContentHash[:],0
}
func probeContent(v fetch.Result,expected string,min int)(document.Prepared,[]string,string){
 var zero document.Prepared
 if v.URL!=expected||v.Status!=200{return zero,nil,"http_unavailable"}
 x,e:=htmltext.Extract(v.Body,v.Header,expected);if e!=nil{return zero,nil,"invalid_html"}
 if x.Restricted{return zero,nil,"noindex"}
 a,e:=document.Prepare(x.Input);if e!=nil{return zero,nil,"invalid_html"}
 if reason:=document.EvaluateQuality(a);reason.Rejected(){return zero,nil,string(reason)}
 if document.IsAccessChallenge(a){return zero,nil,"weak_content"}
 // Ambiguous/weak pages are held for review, not labelled illegal.
 if a.TokenCount<min||a.Profile.Flags&(document.QualityRepetitive|document.QualityNoTitle|document.QualitySparseLetters)!=0{return zero,nil,"weak_content"}
 var letters,cy int
 for _,r:=range a.Body{if unicode.IsLetter(r){letters++;if unicode.In(r,unicode.Cyrillic){cy++}}}
 if letters==0||cy*100<letters*60{return zero,nil,"non_russian_content"}
 // Conservative second layer for potential adult landing pages; requires
 // review rather than claiming that any single keyword proves illegality.
 for _,w:=range strings.FieldsFunc(strings.ToLower(a.Title+" "+a.Headings),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)}){
  switch w{case "порно","порновидео","porn","porno","xxx","казино","casino","эскорт":return zero,nil,"weak_content"}
 }
 return a,x.Links,""
}
