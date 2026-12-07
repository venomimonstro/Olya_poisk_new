// Package websearch renders the anonymous search interface. It does not
// start a listener; deployment must supply an initialized search engine.
package websearch

import (
 "bytes"
 "context"
 "errors"
 "html/template"
 "net/http"
 "net/url"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)

type Searcher interface { Search(context.Context,string)([]search.Hit,error) }
type DetailedSearcher interface { SearchDetailed(context.Context,string)(search.SearchResult,error) }
type Handler struct { engine Searcher }
func New(engine Searcher)(*Handler,error){if engine==nil{return nil,errors.New("missing search engine")};return &Handler{engine},nil}
type page struct{ Query,Message,Suggestion string; Results []search.Hit; Searched bool }
var layout=template.Must(template.New("search").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex,follow"><title>AIONET — поиск</title><link rel="stylesheet" href="/assets/search.css"></head><body><header><a class="brand" href="/">aionet</a></header><main class="{{if .Searched}}results{{else}}home{{end}}"><form action="/search" method="get" role="search"><label for="q">Поиск в интернете</label><div class="bar"><input id="q" name="q" value="{{.Query}}" maxlength="256" required autocomplete="off"><button type="submit">Найти</button></div></form>{{if .Message}}<p role="status" class="notice">{{.Message}}</p>{{end}}{{if .Suggestion}}<p class="notice">Возможно, вы имели в виду: <a href="/search?q={{.Suggestion | urlquery}}">{{.Suggestion}}</a></p>{{end}}{{range .Results}}<article><p class="host">{{.Host}}</p><h2><a href="{{.URL}}" rel="noreferrer noopener">{{.Title}}</a></h2><p>{{.Snippet}}</p></article>{{end}}</main></body></html>`))
const css=`*{box-sizing:border-box}body{margin:0;color:#24272b;background:#fff;font:16px/1.5 system-ui,sans-serif}header{padding:20px 24px;border-bottom:1px solid #e8e9eb}.brand{font-size:30px;font-weight:800;letter-spacing:-.06em;color:#20242a;text-decoration:none}.home{max-width:680px;margin:17vh auto;padding:24px}.results{max-width:780px;padding:24px;margin:0 auto}label{display:block;color:#575c64;margin-bottom:8px}.bar{display:flex;gap:8px}input{min-width:0;flex:1;padding:13px;border:1px solid #b8bdc6;border-radius:10px;font:inherit}button{padding:12px 20px;background:#225dc5;color:white;border:0;border-radius:10px;font:inherit}button:focus-visible,input:focus-visible,a:focus-visible{outline:3px solid #739eff;outline-offset:3px}article{margin:24px 0}article p{margin:5px 0}.host{font-size:14px;color:#505760;overflow-wrap:anywhere}h2{font-size:20px;font-weight:550;margin:3px 0}h2 a{color:#174ea6;overflow-wrap:anywhere}.notice{margin:24px 0;color:#575c64}@media(max-width:480px){.home{margin:10vh auto}header,.results{padding:16px}button{padding:10px}}`
func(h *Handler) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
 w.Header().Set("Permissions-Policy","camera=(), microphone=(), geolocation=()")
 w.Header().Set("Cache-Control","no-store")
 if r.Method!=http.MethodGet{w.Header().Set("Allow","GET");http.Error(w,"Method not allowed",405);return}
 if len(r.URL.RawQuery)>4096{http.Error(w,"Query too long",400);return}
 switch r.URL.Path{
 case "/assets/search.css":w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write([]byte(css));return
 case "/":h.render(w,200,page{});return
 case "/search":
 default:http.NotFound(w,r);return
 }
 values,err:=url.ParseQuery(r.URL.RawQuery)
 if err!=nil||len(values)!=1||len(values["q"])!=1{h.render(w,400,page{Searched:true,Message:"Введите корректный запрос."});return}
 q:=values.Get("q");p:=page{Searched:true}
 if _,err=search.Parse(q);err!=nil{p.Message="Запрос не поддерживается. Проверьте поисковые операторы.";h.render(w,400,p);return};p.Query=q
 var hits []search.Hit
 if detailed,ok:=h.engine.(DetailedSearcher);ok{
  var result search.SearchResult
  result,err=detailed.SearchDetailed(r.Context(),q);hits=result.Hits
  if err==nil&&len(hits)==0{if _,e:=search.Parse(result.Suggestion);e==nil&&result.Suggestion!=q{p.Suggestion=result.Suggestion}}
 }else{hits,err=h.engine.Search(r.Context(),q)}
 switch {
 case errors.Is(err,search.ErrBusy):w.Header().Set("Retry-After","2");p.Message="Поиск перегружен. Попробуйте ещё раз.";h.render(w,429,p)
 case errors.Is(err,search.ErrQuery):p.Message="Запрос не поддерживается.";h.render(w,400,p)
 case err!=nil||len(hits)>10:w.Header().Set("Retry-After","5");p.Message="Поиск временно недоступен.";h.render(w,503,p)
 default:p.Results=hits;if len(hits)==0{p.Message="В текущем индексе не найдено подходящих документов."};h.render(w,200,p)
 }
}
func(h *Handler) render(w http.ResponseWriter,status int,p page){
 var b bytes.Buffer
 if err:=layout.Execute(&b,p);err!=nil{http.Error(w,"Page unavailable",500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(status);w.Write(b.Bytes())
}
