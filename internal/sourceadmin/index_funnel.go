package sourceadmin

import(
 "bytes"
 "context"
 _ "embed"
 "encoding/json"
 "html/template"
 "net/http"
 "strconv"
 "strings"
 "time"
)
type IndexFunnel struct{
 Candidates,Pending,Retry,Probing,Review,Rejected,Admitted,Due int64
 CommonCrawl int64 `json:"common_crawl"`
 LiveInternet int64 `json:"liveinternet"`
 CapacityWait int64 `json:"capacity_wait"`
 AdmittedHour int64 `json:"admitted_hour"`
 AdmittedDay int64 `json:"admitted_day"`
 Sites,Approved,Stored,Pages,Queued,Leased,Done,Failed,Paused,Retained,Outbox int64
 PublishedSites int64 `json:"published_sites"`
 SchedulerDue int64 `json:"scheduler_due"`
 PendingLimit int64 `json:"pending_limit"`
 RetainedLimit int64 `json:"retained_limit"`
 HTTPUsed int64 `json:"http_used"`
 HTTPLimit int64 `json:"http_limit"`
 DiscoveryUsed int64 `json:"discovery_used"`
 DiscoveryLimit int64 `json:"discovery_limit"`
 Reasons map[string]int64
}
type FunnelSnapshot struct{Sample time.Time; IndexFunnel; Stale bool}
type FunnelReport struct{Current *FunnelSnapshot;History []FunnelSnapshot}
type FunnelBackend interface{IndexFunnel(context.Context)(FunnelReport,error)}
func(s Store) IndexFunnel(ctx context.Context)(FunnelReport,error){
 var out FunnelReport
 var v FunnelSnapshot;var raw []byte
 if e:=s.DB.QueryRowContext(ctx,"SELECT sampled_at,stats FROM project.index_funnel WHERE singleton").Scan(&v.Sample,&raw);e!=nil{return out,e}
 if e:=json.Unmarshal(raw,&v.IndexFunnel);e!=nil{return out,e}
 v.Stale=time.Since(v.Sample)>15*time.Minute;out.Current=&v
 rows,e:=s.DB.QueryContext(ctx,"SELECT sampled_at,stats FROM project.index_funnel_hourly ORDER BY hour DESC LIMIT 48");if e!=nil{return out,e};defer rows.Close()
 for rows.Next(){var n FunnelSnapshot;var data []byte;if e=rows.Scan(&n.Sample,&data);e!=nil{return out,e};if e=json.Unmarshal(data,&n.IndexFunnel);e!=nil{return out,e};out.History=append(out.History,n)}
 return out,rows.Err()
}
func funnelNumber(n int64)string{
 s:=strconv.FormatInt(n,10);if n<0{return s};var b strings.Builder
 for i,r:=range s{if i>0&&(len(s)-i)%3==0{b.WriteRune('\u202f')};b.WriteRune(r)};return b.String()
}
func funnelPct(a,b int64)string{if b<=0{return "—"};return strconv.FormatFloat(float64(a)*100/float64(b),'f',2,64)+"%"}
func funnelRatio(a,b int64)string{if b<=0{return "—"};return strconv.FormatFloat(float64(a)/float64(b),'f',2,64)}
//go:embed index_funnel.html
var funnelHTML string
var funnelLayout=template.Must(template.New("funnel").Funcs(template.FuncMap{"num":funnelNumber,"pct":funnelPct,"ratio":funnelRatio,"sub":func(a,b int64)int64{return a-b},"add":func(a,b int64)int64{return a+b}}).Parse(funnelHTML))
func(h *Admin) serveIndexFunnel(w http.ResponseWriter,ctx context.Context){
 var p FunnelReport
 if s,ok:=h.store.(FunnelBackend);ok{p,_=s.IndexFunnel(ctx)}
 var b bytes.Buffer
 if funnelLayout.Execute(&b,p)!=nil||b.Len()>512<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
