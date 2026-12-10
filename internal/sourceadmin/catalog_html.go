package sourceadmin

import (
 "context"
 "crypto/subtle"
 "html/template"
 "io"
 "mime"
 "net/http"
 "strings"
)

const maxCatalogUpload=4<<20
var catalogHTMLLayout=template.Must(template.New("catalog-html").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Импорт HTML — AIONET</title><link rel="stylesheet" href="/admin.css"></head><body><header><h1>AIONET / Импорт HTML</h1></header><main><nav><a href="/">Источники</a><a href="/catalog-html">Импорт HTML</a></nav><h2>Загрузка сохранённых страниц LiveInternet</h2><p>Откройте доступный рейтинг в браузере и сохраните страницы в формате HTML после отображения списка. Можно выбрать несколько файлов (общий размер до 4 МБ). Извлечение не делает сетевых запросов и не исполняет JavaScript. Предпросмотр содержит до 200 уникальных кандидатов.</p><form method="post" enctype="multipart/form-data" action="/catalog-html"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>HTML-файлы<input type="file" name="html" accept=".html,.htm,text/html" multiple required></label><button>Извлечь домены</button></form>{{if .Message}}<p role="status">{{.Message}}</p>{{end}}{{range .Batches}}<section><h2>Пакет {{.Number}} — {{.Count}} сайтов</h2><form method="post" action="/import"><input type="hidden" name="csrf" value="{{$.CSRF}}"><label>Проверьте домены<textarea name="origins" rows="12" cols="55" required>{{.Origins}}</textarea></label><label>Лимит страниц<input name="limit" type="number" min="1" max="2000" value="100" required></label><label>Основание<input name="reason" maxlength="1024" value="LiveInternet: сохранённая страница рейтинга, проверено оператором" required></label><label><input type="checkbox" name="reviewed" value="yes">Допустить новые сайты и запустить обход (подтверждаю проверку прав и ограничений)</label><button>Импортировать пакет</button></form></section>{{end}}</main></body></html>`))
type htmlBatch struct{Number,Count int; Origins string}
func(h *Admin)renderCatalogHTML(w http.ResponseWriter,sites []string,message string){
 var batches []htmlBatch
 for i:=0;i<len(sites);i+=100{end:=i+100;if end>len(sites){end=len(sites)};batches=append(batches,htmlBatch{len(batches)+1,end-i,strings.Join(sites[i:end],"\n")})}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 _=catalogHTMLLayout.Execute(w,struct{CSRF,Message string;Batches []htmlBatch}{h.csrf,message,batches})
}
// Uploaded HTML is parsed as inert data. No arbitrary URL is fetched, no
// file is written to disk and no policy is changed by the preview.
func(h *Admin)importCatalogHTML(w http.ResponseWriter,r *http.Request,ctx context.Context){
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if media!="multipart/form-data"||e!=nil||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return}
 r.Body=http.MaxBytesReader(w,r.Body,maxCatalogUpload)
 reader,e:=r.MultipartReader();if e!=nil{w.WriteHeader(400);return}
 var sites []string;seen:=map[string]bool{}
 token:="";haveToken:=false;files:=0;empty:=0
 for{
  if ctx.Err()!=nil{w.WriteHeader(408);return}
  part,e:=reader.NextPart();if e==io.EOF{break};if e!=nil{w.WriteHeader(400);return}
  name:=part.FormName()
  if name=="csrf"&&part.FileName()==""&&!haveToken{b,e:=io.ReadAll(io.LimitReader(part,129));part.Close();if e!=nil||len(b)>128{w.WriteHeader(400);return};token=string(b);haveToken=true;continue}
  if name!="html"||part.FileName()==""||files>=10{part.Close();w.WriteHeader(400);return}
  files++
  raw,e:=io.ReadAll(io.LimitReader(part,(768<<10)+1));part.Close();if e!=nil||len(raw)>768<<10{w.WriteHeader(413);return}
  parsed,e:=parseCatalog(raw);if e!=nil{empty++;continue}
  for _,v:=range parsed{if !seen[v]{seen[v]=true;sites=append(sites,v);if len(sites)>200{http.Error(w,"Более 200 доменов: разделите файлы на меньшие группы.",400);return}}}
 }
 if !haveToken||subtle.ConstantTimeCompare([]byte(token),[]byte(h.csrf))!=1{w.WriteHeader(403);return}
 if files==0{w.WriteHeader(400);return}
 message:="Проверьте найденные домены. После импорта они появятся в источниках."
 if empty>0{message+=" Некоторые файлы не содержат распознанных ссылок статистики."}
 if len(sites)==0{message="Ни одной ссылки статистики не найдено. Проверьте, что сохранена отрисованная страница рейтинга, а не исходная JS-оболочка."}
 h.renderCatalogHTML(w,sites,message)
}
