package business

import(
 "bytes"
 "context"
 "errors"
 "html/template"
 "net/http"
 "net/url"
 "time"
)
type Directory interface{Find(context.Context,string,string,string)([]PublicResult,error)}
type WebHandler struct{search Directory;slots chan struct{}}
func NewWebHandler(s Directory,n int)(*WebHandler,error){
 if s==nil||n<1||n>8{return nil,ErrInvalid};return &WebHandler{s,make(chan struct{},n)},nil
}
type directoryPage struct{Query,Category,Region,Message string;Results []PublicResult;Searched bool}
var directoryLayout=template.Must(template.New("business").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex,follow"><title>AIONET — компании</title><link rel="stylesheet" href="/assets/search.css"></head>
<body><header><a class="brand" href="/">aionet</a> · <a href="/">Интернет</a> · Компании</header><main class="results"><h1>Поиск компаний</h1>
<form method="get" action="/business" role="search"><label for="q">Название компании</label><div class="bar"><input name="q" id="q" value="{{.Query}}" maxlength="256"><button>Найти</button></div><p><label for="category">Категория (код)</label> <input name="category" id="category" value="{{.Category}}" maxlength="64" placeholder="auto"></p><p><label for="region">Регион (код)</label> <input name="region" id="region" value="{{.Region}}" maxlength="64" placeholder="moscow"></p><small>Введите название либо категорию и регион. Коды зависят от загруженного каталога.</small></form>
{{if .Message}}<p class="notice" role="status">{{.Message}}</p>{{end}}{{if .Searched}}<p>До 20 филиалов за запрос. Уточняйте название и регион для других результатов.</p>{{end}}
{{range .Results}}<article><h2>{{if .Website}}<a href="{{.Website}}" rel="noopener noreferrer">{{.Name}}</a>{{else}}{{.Name}}{{end}}</h2><p>{{.Category}} · {{.Region}}</p>{{if .Address}}<p>{{.Address}}</p>{{end}}<p class="host">Источник: {{.Source}} · Наблюдение: {{.ObservedAt}}</p></article>{{end}}
<p>Расширенные фильтры CMS и домена доступны через авторизованный Business Search API. Данные зависят от срока разрешения источника.</p></main></body></html>`))
func(h *WebHandler)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
 if r.URL.Path!="/business"{http.NotFound(w,r);return}
 if r.Method!=http.MethodGet{w.Header().Set("Allow","GET");w.WriteHeader(405);return}
 if len(r.URL.RawQuery)>2048{w.WriteHeader(400);return}
 p:=directoryPage{};status:=200
 if r.URL.RawQuery!=""{
  q,e:=url.ParseQuery(r.URL.RawQuery)
  if e!=nil{w.WriteHeader(400);return}
  for k,v:=range q{if (k!="q"&&k!="category"&&k!="region")||len(v)!=1{w.WriteHeader(400);return}}
  p.Query,p.Category,p.Region=q.Get("q"),q.Get("category"),q.Get("region");p.Searched=true
  if len(p.Query)>256||len(p.Category)>64||len(p.Region)>64{w.WriteHeader(400);return}
  select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
  ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second);defer cancel()
  p.Results,e=h.search.Find(ctx,p.Query,p.Category,p.Region)
  switch{case errors.Is(e,ErrInvalid):status=400;p.Message="Введите название или категорию и регион."
  case e!=nil||len(p.Results)>PublicLimit||ctx.Err()!=nil:status=503;p.Message="Каталог временно недоступен."
  case len(p.Results)==0:p.Message="Компании не найдены. Уточните запрос."}
  if status!=200{p.Results=nil}
 }
 var b bytes.Buffer;if e:=directoryLayout.Execute(&b,p);e!=nil{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(status);w.Write(b.Bytes())
}
