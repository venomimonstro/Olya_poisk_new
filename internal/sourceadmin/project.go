package sourceadmin

import(
 "bytes"
 "context"
 "encoding/json"
 "html/template"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode/utf8"
)
type ProjectSettings struct{Head,Body,Footer,Counter,Placement string;Enabled bool;Cost,Revenue int64}
type ProjectIndex struct{
 Sites int64;Approved int64;Pages int64;PublishedSites int64 `json:"published_sites"`
 Candidates int64;PendingCandidates int64 `json:"pending_candidates"`;Admitted int64;Queued int64;Leased int64;Failed int64;Outbox int64
 HTTPUsed int64 `json:"http_used"`;HTTPLimit int64 `json:"http_limit"`;DiscoveryUsed int64 `json:"discovery_used"`;DiscoveryLimit int64 `json:"discovery_limit"`
 PendingLimit int64 `json:"pending_limit"`;RetainedLimit int64 `json:"retained_limit"`;Retained int64
 AISpent int64 `json:"ai_spent_micro"`;AIReserved int64 `json:"ai_reserved_micro"`;AICap int64 `json:"ai_cap_micro"`;AIPaused bool `json:"ai_paused"`;AIDialogs int64 `json:"ai_dialogs"`
 Reasons map[string]int64
}
type ProjectDay struct{Day string;Index ProjectIndex}
type TrafficTotal struct{Label string;Requests,Views,Errors int64}
type ProjectReport struct{Settings ProjectSettings;Index *ProjectIndex;Sample time.Time;History []ProjectDay;Days,Routes,Devices,Channels []TrafficTotal;Total TrafficTotal;Stale bool}
type ProjectBackend interface{
 ProjectReport(context.Context,int)(ProjectReport,error)
 ProjectSettings(context.Context)(ProjectSettings,error)
 SaveProjectSettings(context.Context,ProjectSettings)error
}
var counterID=regexp.MustCompile("^[1-9][0-9]{0,11}$")
var counterSnippet=regexp.MustCompile("ym\\s*\\(\\s*([1-9][0-9]{0,11})\\s*,\\s*['\"]init['\"]")
func normalizeProject(s ProjectSettings)(ProjectSettings,error){
 s.Counter="";s.Placement=""
 for _,v:=range []struct{slot,code string}{{"head",s.Head},{"body",s.Body},{"footer",s.Footer}}{
  if !utf8.ValidString(v.code)||len(v.code)>12000{return s,ErrInvalid}
  code:=strings.TrimSpace(v.code);if code==""{continue}
  id:=code
  if !counterID.MatchString(id){
   matches:=counterSnippet.FindAllStringSubmatch(code,3)
   if len(matches)!=1||!strings.Contains(code,"https://mc.yandex.ru/metrika/tag.js"){return s,ErrInvalid}
   id=matches[0][1]
  }
  if s.Counter!=""{return s,ErrInvalid}
  s.Counter=id;s.Placement=v.slot
 }
 if s.Enabled&&s.Counter==""||s.Cost<0||s.Cost>1000000000||s.Revenue<0||s.Revenue>1000000000{return s,ErrInvalid}
 return s,nil
}
func(s Store) ProjectSettings(ctx context.Context)(ProjectSettings,error){
 var p ProjectSettings
 e:=s.DB.QueryRowContext(ctx,"SELECT head_code,body_code,footer_code,counter_id,placement,enabled,monthly_cost,monthly_revenue FROM project.settings WHERE singleton").Scan(&p.Head,&p.Body,&p.Footer,&p.Counter,&p.Placement,&p.Enabled,&p.Cost,&p.Revenue)
 return p,e
}
func(s Store) SaveProjectSettings(ctx context.Context,p ProjectSettings)error{
 p,e:=normalizeProject(p);if e!=nil{return e}
 _,e=s.DB.ExecContext(ctx,"UPDATE project.settings SET head_code=$1,body_code=$2,footer_code=$3,counter_id=$4,placement=$5,enabled=$6,monthly_cost=$7,monthly_revenue=$8 WHERE singleton",p.Head,p.Body,p.Footer,p.Counter,p.Placement,p.Enabled,p.Cost,p.Revenue);return e
}
func(s Store) ProjectReport(ctx context.Context,days int)(ProjectReport,error){
 var p ProjectReport;var e error
 if days!=7&&days!=30&&days!=90{return p,ErrInvalid}
 if p.Settings,e=s.ProjectSettings(ctx);e!=nil{return p,e}
 rows,e:=s.DB.QueryContext(ctx,"SELECT day::text,sampled_at,stats FROM project.index_daily ORDER BY day DESC LIMIT $1",days);if e!=nil{return p,e}
 for rows.Next(){var d ProjectDay;var stamp time.Time;var raw []byte;if e=rows.Scan(&d.Day,&stamp,&raw);e!=nil{rows.Close();return p,e};if e=json.Unmarshal(raw,&d.Index);e!=nil{rows.Close();return p,e};if p.Index==nil{v:=d.Index;p.Index=&v;p.Sample=stamp};p.History=append(p.History,d)}
 e=rows.Err();rows.Close();if e!=nil{return p,e}
 p.Stale=p.Index!=nil&&time.Since(p.Sample)>15*time.Minute
 // The four group-by dimensions are fixed SQL, never user input.
 rows,e=s.DB.QueryContext(ctx,"SELECT CASE WHEN grouping(day)=0 THEN 'day' WHEN grouping(route)=0 THEN 'route' WHEN grouping(device)=0 THEN 'device' WHEN grouping(channel)=0 THEN 'channel' ELSE 'total' END,coalesce(day::text,route,device,channel,'total'),coalesce(sum(requests),0),coalesce(sum(views),0),coalesce(sum(errors),0) FROM project.traffic WHERE day>=(now() AT TIME ZONE 'UTC')::date-($1::integer-1) GROUP BY GROUPING SETS ((day),(route),(device),(channel),()) ORDER BY 1,2",days);if e!=nil{return p,e};defer rows.Close()
 for rows.Next(){var kind string;var v TrafficTotal;if e=rows.Scan(&kind,&v.Label,&v.Requests,&v.Views,&v.Errors);e!=nil{return p,e};switch kind{case "day":p.Days=append(p.Days,v);case "route":p.Routes=append(p.Routes,v);case "device":p.Devices=append(p.Devices,v);case "channel":p.Channels=append(p.Channels,v);case "total":p.Total=v}}
 return p,rows.Err()
}
var projectLayout=template.Must(template.New("project").Funcs(template.FuncMap{
 "rub":func(n int64)string{return strconv.FormatFloat(float64(n)/1000000,'f',2,64)},
 "sub":func(a,b int64)int64{return a-b},
 "percent":func(a,b int64)string{if b<=0{return "—"};return strconv.FormatFloat(100*float64(a)/float64(b),'f',1,64)+"%"},
}).Parse(projectHTML))
var projectSettingsLayout=template.Must(template.New("settings").Parse(projectSettingsHTML))
func(h *Admin) serveProject(w http.ResponseWriter,ctx context.Context,days int){
 s,ok:=h.store.(ProjectBackend);if !ok{w.WriteHeader(503);return}
 p,e:=s.ProjectReport(ctx,days);if e!=nil{http.Error(w,"Аналитика недоступна. Проверьте сборщик и миграцию.",503);return}
 var b bytes.Buffer
 if projectLayout.Execute(&b,p)!=nil||b.Len()>512<<10{w.WriteHeader(500);return};w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
func(h *Admin) serveProjectSettings(w http.ResponseWriter,ctx context.Context){
 s,ok:=h.store.(ProjectBackend);if !ok{w.WriteHeader(503);return}
 p,e:=s.ProjectSettings(ctx);if e!=nil{w.WriteHeader(503);return}
 var b bytes.Buffer;if projectSettingsLayout.Execute(&b,struct{CSRF string;Settings ProjectSettings}{h.csrf,p})!=nil{w.WriteHeader(500);return};w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
func(h *Admin) saveProject(w http.ResponseWriter,r *http.Request,ctx context.Context){
 if !formFields(r,"csrf","head","body","footer","cost","revenue","enabled"){w.WriteHeader(400);return}
 g:=r.PostForm.Get;cost,e:=strconv.ParseInt(g("cost"),10,64);revenue,e2:=strconv.ParseInt(g("revenue"),10,64)
 if e!=nil||e2!=nil||g("enabled")!="yes"&&g("enabled")!="no"{w.WriteHeader(400);return}
 p,e:=normalizeProject(ProjectSettings{Head:g("head"),Body:g("body"),Footer:g("footer"),Cost:cost,Revenue:revenue,Enabled:g("enabled")=="yes"})
 if e!=nil{http.Error(w,"Укажите один номер счётчика Метрики или стандартный код в одном из трёх полей. Произвольный код не исполняется. Проверьте суммы.",400);return}
 s,ok:=h.store.(ProjectBackend);if !ok{w.WriteHeader(503);return};if s.SaveProjectSettings(ctx,p)!=nil{w.WriteHeader(503);return};http.Redirect(w,r,"/project-settings",303)
}
