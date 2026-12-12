package wordstat

import(
 "bytes"
 "context"
 "database/sql"
 "html/template"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)
type Store struct{DB *sql.DB}
func Phrase(raw string)string{
 if len(raw)>512||!utf8.ValidString(raw){return ""}
 s:=strings.ToLower(strings.Join(strings.Fields(raw)," "))
 if len(s)<2||len(s)>128||strings.ContainsAny(s,"@./:") {return ""}
 for _,r:=range s{if !unicode.IsLetter(r)&&r!=' '&&r!='-'{return ""}}
 return s
}
// Only allowlisted phrases reach aggregate storage; no raw query log.
func(s Store) Observe(ctx context.Context,raw string){
 p:=Phrase(raw);if p==""||s.DB==nil{return}
 ctx,cancel:=context.WithTimeout(ctx,100*time.Millisecond);defer cancel()
 _,_=s.DB.ExecContext(ctx,"SELECT wordstat.observe($1)",p)
}
type Item struct{Phrase string;Requests int64}
func(s Store) Report(ctx context.Context,raw string,days int)([]Item,error){
 p:=Phrase(raw);if p==""||s.DB==nil||(days!=7&&days!=30&&days!=90){return nil,sql.ErrNoRows}
 rows,e:=s.DB.QueryContext(ctx,"SELECT phrase,requests FROM wordstat.report($1,$2)",p,days);if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Item,0,50)
 for rows.Next(){var r Item;if e=rows.Scan(&r.Phrase,&r.Requests);e!=nil{return nil,e};if len(out)>=50||r.Requests<20||Phrase(r.Phrase)!=r.Phrase{return nil,sql.ErrNoRows};out=append(out,r)}
 return out,rows.Err()
}
type page struct{Query,Message string;Days int;Items []Item}
var layout=template.Must(template.New("wordstat").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,follow"><title>AIONET KeyStat</title><link rel="stylesheet" href="/assets/search.css"></head><body><header><a class="brand" href="/">aionet</a></header><main class="results"><h1>KeyStat — статистика запросов</h1><p>Собственные агрегаты AIONET по разрешённым публичным фразам. Запросы, не пользователи; не данные Яндекса. Учитываются завершённые дни UTC, показываются фразы от 20 запросов за период.</p><form method="get" action="/keystat"><label>Начало фразы <input name="q" value="{{.Query}}" maxlength="128" required></label><label>Дней <select name="days"><option value="7" {{if eq .Days 7}}selected{{end}}>7</option><option value="30" {{if eq .Days 30}}selected{{end}}>30</option><option value="90" {{if eq .Days 90}}selected{{end}}>90</option></select></label><button>Показать</button></form>{{if .Message}}<p role="status">{{.Message}}</p>{{end}}{{range .Items}}<article><h2>{{.Phrase}}</h2><p>{{.Requests}} запросов</p></article>{{end}}</main></body></html>`))
func(s Store) Handler()http.Handler{
 slots:=make(chan struct{},2)
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
  if r.URL.Path!="/keystat"||r.Method!="GET"||len(r.URL.RawQuery)>1024{w.WriteHeader(400);return}
  p:=page{Days:30};status:=200
  if r.URL.RawQuery!=""{
   q,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil||len(q)!=2||len(q["q"])!=1||len(q["days"])!=1{w.WriteHeader(400);return}
   p.Query=Phrase(q.Get("q"));p.Days,e=strconv.Atoi(q.Get("days"));if e!=nil||p.Query==""||(p.Days!=7&&p.Days!=30&&p.Days!=90){w.WriteHeader(400);return}
   select{case slots<-struct{}{}:defer func(){<-slots}();default:w.WriteHeader(429);return}
   ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second);defer cancel()
   p.Items,e=s.Report(ctx,p.Query,p.Days);if e!=nil{status=503;p.Items=nil;p.Message="Статистика временно недоступна."}else if len(p.Items)==0{p.Message="Недостаточно данных для выбранной фразы."}
  }
  var b bytes.Buffer;if layout.Execute(&b,p)!=nil{w.WriteHeader(500);return};w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(status);w.Write(b.Bytes())
 })
}
