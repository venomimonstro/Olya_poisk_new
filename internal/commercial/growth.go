package commercial

import (
 "bytes"
 "context"
 "encoding/csv"
 "html/template"
 "mime"
 "net/http"
 "strconv"
 "strings"
 "time"
 "unicode"

 "github.com/venomimonstro/Olya_poisk_new/internal/business"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// The optional browser console consumes the identical paid product quota as
// the JSON API. Keys are sent only in a same-origin POST, never echoed.
func NewHandlerWithGrowth(a Authorizer,s SiteSearch,b BusinessSearch,n int,origin string)(*Handler,error){
 h,e:=NewHandler(a,s,b,n);if e!=nil{return nil,e}
 if origin!=""{
  normalized,e:=registry.Normalize(origin)
  if e!=nil||normalized!=origin+"/"||!strings.HasPrefix(origin,"https://"){return nil,ErrDenied}
  h.growthOrigin=origin
 }
 return h,nil
}
type growthPage struct{Filter business.Filter;Rows []business.Result;Searched bool;Next int64}
var growthLayout=template.Must(template.New("growth").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>AIONET Growth Engine</title></head><body><main><h1>AIONET Growth Engine</h1><p>Поиск организаций и филиалов с разрешёнными к использованию данными. Каждое обращение и выгрузка используют квоту Business Search API.</p>
<form action="/growth" method="post" autocomplete="off"><p><label>API-ключ Business Search <input type="password" name="key" maxlength="64" minlength="64" required autocomplete="off"></label></p>
<p><label>Название <input name="q" maxlength="256" value="{{.Filter.Query}}"></label></p><p><label>Категория <input name="category" maxlength="64" value="{{.Filter.Category}}"></label> <label>Регион <input name="region" maxlength="64" value="{{.Filter.Region}}"></label></p><p><label>CMS <input name="cms" maxlength="64" value="{{.Filter.CMS}}"></label> <label>Домен <input name="host" maxlength="253" value="{{.Filter.Host}}"></label></p><p><label>После ID <input name="after" inputmode="numeric" maxlength="19" value="{{.Filter.After}}"></label> <label>Лимит <input name="limit" type="number" min="1" max="50" value="{{.Filter.Limit}}" required></label></p>
<button name="mode" value="search">Найти</button> <button name="mode" value="csv">Выгрузить CSV</button></form>
{{if .Searched}}<h2>Результаты: {{len .Rows}}</h2>{{if .Next}}<p>Для следующей страницы укажите «После ID»: {{.Next}} и повторно введите ключ. Наличие следующей записи не гарантируется.</p>{{end}}<table><thead><tr><th>ID</th><th>Компания</th><th>Сайт</th><th>Категория</th><th>CMS</th><th>Регион</th><th>Адрес</th><th>Источник / дата</th></tr></thead><tbody>{{range .Rows}}<tr><td>{{.ID}}</td><td>{{.Name}}</td><td>{{if .Website}}<a href="{{.Website}}" rel="noopener noreferrer">{{.Website}}</a>{{end}}</td><td>{{.Category}}</td><td>{{.CMS}}</td><td>{{.Region}}</td><td>{{.Address}}</td><td>{{.Source}} / {{.ObservedAt}}</td></tr>{{else}}<tr><td colspan="8">Нет результатов.</td></tr>{{end}}</tbody></table>{{end}}
<p>CMS — наблюдение источника, а не гарантированная текущая технология. Не используйте данные для спама. Ключ не отображается в ответе; не сохраняйте его в менеджере браузера на общих устройствах.</p></main></body></html>`))
func(h *Handler) serveGrowth(w http.ResponseWriter,r *http.Request){
 if h.growthOrigin==""{w.WriteHeader(404);return}
 w.Header().Set("Content-Security-Policy","default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("X-Frame-Options","DENY")
 if r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(400);return}
 p:=growthPage{Filter:business.Filter{Limit:20}}
 if r.Method==http.MethodGet{renderGrowth(w,p);return}
 if r.Method!=http.MethodPost{w.Header().Set("Allow","GET, POST");w.WriteHeader(405);return}
 if len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=h.growthOrigin{w.WriteHeader(403);return}
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if len(r.Header.Values("Content-Type"))!=1||e!=nil||media!="application/x-www-form-urlencoded"||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(415);return}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 if e=r.ParseForm();e!=nil{w.WriteHeader(400);return}
 fields:=[]string{"key","q","category","region","cms","host","after","limit","mode"}
 if len(r.PostForm)!=len(fields){w.WriteHeader(400);return}
 for _,k:=range fields{if len(r.PostForm[k])!=1{w.WriteHeader(400);return}}
 get:=r.PostForm.Get
 key,e:=Parse(get("key"));if e!=nil{w.WriteHeader(401);return}
 r.PostForm.Del("key");r.Form.Del("key")
 after,e:=strconv.ParseInt(get("after"),10,64);if e!=nil||strconv.FormatInt(after,10)!=get("after"){w.WriteHeader(400);return}
 limit,e:=strconv.Atoi(get("limit"));if e!=nil||strconv.Itoa(limit)!=get("limit"){w.WriteHeader(400);return}
 f:=business.Filter{Query:get("q"),Category:get("category"),Region:get("region"),CMS:get("cms"),Host:get("host"),After:after,Limit:limit}
 mode:=get("mode")
 if !f.Valid()||(mode!="search"&&mode!="csv"){w.WriteHeader(400);return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
 grant,e:=h.access.Reserve(ctx,key,"business_search");if e!=nil{status(w,e);return}
 if grant.Product!="business_search"||grant.Project==""||grant.Origin!=""{w.WriteHeader(403);return}
 rows,e:=h.business.Search(ctx,f);if e!=nil{status(w,e);return}
 if len(rows)>f.Limit{w.WriteHeader(503);return}
 last:=f.After
 for _,r:=range rows{if r.ID<=last{w.WriteHeader(503);return};last=r.ID}
 if e=h.access.Confirm(ctx,key,"business_search",grant);e!=nil{status(w,e);return}
 if ctx.Err()!=nil{w.WriteHeader(503);return}
 if mode=="csv"{
  raw,e:=growthCSV(rows);if e!=nil||len(raw)>1<<20{w.WriteHeader(503);return}
  w.Header().Set("Content-Type","text/csv; charset=utf-8")
  w.Header().Set("Content-Disposition","attachment; filename=aionet-business.csv")
  w.Write(raw);return
 }
 p.Filter=f;p.Rows=rows;p.Searched=true
 if len(rows)==f.Limit{p.Next=last}
 renderGrowth(w,p)
}
func renderGrowth(w http.ResponseWriter,p growthPage){
 var b bytes.Buffer
 if e:=growthLayout.Execute(&b,p);e!=nil||b.Len()>1<<20{w.WriteHeader(503);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
// Protect common spreadsheet formula prefixes, including leading whitespace.
func safeCSV(s string)string{
 trimmed:=strings.TrimLeftFunc(s,unicode.IsSpace)
 if strings.HasPrefix(s,"\t")||strings.HasPrefix(s,"\r")||strings.HasPrefix(s,"\n")||trimmed!=""&&strings.ContainsRune("=+-@＝＋－＠",[]rune(trimmed)[0]){return "'"+s};return s
}
func growthCSV(rows []business.Result)([]byte,error){
 var b bytes.Buffer
 b.WriteString("\ufeff");w:=csv.NewWriter(&b);w.Comma=';'
 if e:=w.Write([]string{"id","organization_id","name","website","category","cms","region","address","source","observed_at"});e!=nil{return nil,e}
 for _,r:=range rows{
  fields:=[]string{strconv.FormatInt(r.ID,10),strconv.FormatInt(r.OrganizationID,10),r.Name,r.Website,r.Category,r.CMS,r.Region,r.Address,r.Source,r.ObservedAt}
  for i:=2;i<len(fields);i++{fields[i]=safeCSV(fields[i])}
  if e:=w.Write(fields);e!=nil{return nil,e}
 }
 w.Flush();return b.Bytes(),w.Error()
}
