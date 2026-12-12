package websearch
import(
 "context"
 "database/sql"
 _ "embed"
 "net/http"
 "regexp"
 "sync/atomic"
 "time"
)
type counterConfig struct{ID,Placement string;Observed time.Time}
type ProjectCounter struct{value atomic.Pointer[counterConfig]}
var validCounter=regexp.MustCompile("^[1-9][0-9]{0,11}$")
func(h *Handler) SetProjectCounter(c *ProjectCounter){h.projectCounter=c}
func(c *ProjectCounter) get()*counterConfig{
 if c==nil{return nil};v:=c.value.Load();if v==nil||time.Since(v.Observed)>time.Minute{return nil};return v
}
func(c *ProjectCounter) Run(ctx context.Context,db *sql.DB)error{
 tick:=time.NewTicker(15*time.Second);defer tick.Stop()
 for{
  child,cancel:=context.WithTimeout(ctx,time.Second);v:=counterConfig{}
  e:=db.QueryRowContext(child,"SELECT counter_id,placement FROM project.public_counter").Scan(&v.ID,&v.Placement);cancel()
  if e==nil&&validCounter.MatchString(v.ID)&&(v.Placement=="head"||v.Placement=="body"||v.Placement=="footer"){v.Observed=time.Now();c.value.Store(&v)}else{c.value.Store(nil)}
  select{case <-ctx.Done():return nil;case <-tick.C:}
 }
}
//go:embed project_analytics.js
var projectAnalyticsJS string
func serveProjectAnalytics(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"||r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(400);return}
 w.Header().Set("Content-Type","application/javascript; charset=utf-8")
 w.Header().Set("Cache-Control","public, max-age=300");w.Write([]byte(projectAnalyticsJS))
}
