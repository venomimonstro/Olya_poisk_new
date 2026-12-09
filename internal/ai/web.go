package ai

import(
 "bytes"
 "context"
 "crypto/subtle"
 "database/sql"
 "html/template"
 "mime"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
type Web struct{DB *sql.DB;Service Service;Origin string;slots chan struct{}}
func NewWeb(db *sql.DB,s Service,origin string)(*Web,error){
 n,e:=registry.Normalize(origin)
 if db==nil||s.Search==nil||s.Policy==nil||s.Budget==nil||s.Provider==nil||e!=nil||n!=origin+"/"||!strings.HasPrefix(origin,"https://"){return nil,ErrBudget}
 return &Web{db,s,origin,make(chan struct{},2)},nil
}
type page struct{CSRF,Question,Message string;Answer Answer}
var layout=template.Must(template.New("ai").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>Оля AI — AIONET</title><link rel="stylesheet" href="/workspace/style.css"></head><body><header><a class="brand" href="/workspace">aionet</a></header><main><section><h1>Оля AI</h1><p>Помощник по поиску в собственном индексе AIONET. До пяти запросов в сутки UTC на аккаунт. Ответ содержит выбранные моделью цитаты, а не независимо проверенные факты.</p><p>Запрос и фрагменты передаются Polza AI только после подтверждения. Не вводите личные данные или секреты.</p>{{if .Question}}<article><h2>Ваш вопрос</h2><p>{{.Question}}</p></article>{{end}}<form method="post" action="/workspace/ai"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>Вопрос <textarea name="q" maxlength="256" rows="3" required>{{.Question}}</textarea></label><label><input type="checkbox" name="consent" value="yes" required> Согласен передать запрос и фрагменты поставщику AI</label><button>Отправить в Оля AI</button></form>{{if .Message}}<p role="status">{{.Message}}</p>{{end}}{{if .Answer.Excerpts}}<h2>Оля AI · цитаты из источников</h2>{{end}}{{range .Answer.Excerpts}}<article><h2><a href="{{.URL}}" rel="noopener noreferrer">{{.Title}}</a></h2><blockquote>{{.Quote}}</blockquote></article>{{end}}</section></main></body></html>`))
func cookie(r *http.Request,name string)(string,bool){
 v:="";n:=0;for _,c:=range r.Cookies(){if c.Name==name{v=c.Value;n++}}
 _,e:=identity.SessionDigest(v);return v,n==1&&e==nil
}
func(h *Web) allowed(ctx context.Context,d [32]byte,charge bool)bool{
 var ok bool;return h.DB.QueryRowContext(ctx,"SELECT ai.check_user($1,$2)",d[:],charge).Scan(&ok)==nil&&ok
}
func(h *Web) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
 if r.URL.Path!="/workspace/ai"||r.URL.ForceQuery||r.Method=="POST"&&r.URL.RawQuery!=""||len(r.URL.RawQuery)>4096{w.WriteHeader(404);return}
 if r.Method!="GET"&&r.Method!="POST"{w.WriteHeader(405);return}
 token,ok:=cookie(r,"__Host-oly_session");if !ok{w.WriteHeader(401);return};digest,_:=identity.SessionDigest(token)
 // Bound authentication DB work as well as paid provider work.
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.Header().Set("Retry-After","2");w.WriteHeader(429);return}
 ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second)
 ok=h.allowed(ctx,digest,false);cancel();if !ok{w.WriteHeader(403);return}
 p:=page{};code:=200
 csrf,valid:=cookie(r,"__Host-oly_csrf")
 if r.Method=="GET"{
  if r.URL.RawQuery!="" {
   values,e:=url.ParseQuery(r.URL.RawQuery)
   if e!=nil||len(values)!=1||len(values["q"])!=1{w.WriteHeader(400);return}
   p.Question=strings.TrimSpace(values.Get("q"))
   if _,e=search.Parse(p.Question);e!=nil{w.WriteHeader(400);return}
  }
  if !valid{var e error;csrf,_,e=identity.NewSession();if e!=nil{w.WriteHeader(503);return};http.SetCookie(w,&http.Cookie{Name:"__Host-oly_csrf",Value:csrf,Path:"/",Secure:true,HttpOnly:true,SameSite:http.SameSiteStrictMode,MaxAge:3600})}
 }else{
  if !valid||len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=h.Origin{w.WriteHeader(403);return}
  media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if len(r.Header.Values("Content-Type"))!=1||e!=nil||media!="application/x-www-form-urlencoded"||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(415);return}
  r.Body=http.MaxBytesReader(w,r.Body,2048)
  if r.ParseForm()!=nil||len(r.PostForm)!=3||len(r.PostForm["q"])!=1||len(r.PostForm["csrf"])!=1||len(r.PostForm["consent"])!=1||r.PostForm.Get("consent")!="yes"||subtle.ConstantTimeCompare([]byte(csrf),[]byte(r.PostForm.Get("csrf")))!=1{w.WriteHeader(403);return}
  p.Question=strings.TrimSpace(r.PostForm.Get("q"))
  if _,e:=search.Parse(p.Question);e!=nil{w.WriteHeader(400);return}
  if e:=http.NewResponseController(w).SetWriteDeadline(time.Now().Add(55*time.Second));e!=nil{w.WriteHeader(503);return}
  ctx,cancel:=context.WithTimeout(r.Context(),48*time.Second);defer cancel()
  if !h.allowed(ctx,digest,true){w.WriteHeader(429);return}
  a,e:=h.Service.AnswerExtractive(ctx,p.Question)
  if e!=nil{code=503;p.Message="Нейропоиск временно недоступен или лимит расходов исчерпан."}else if a.Insufficient{p.Message="Недостаточно подтверждённых цитат из разных сайтов."}else{p.Answer=a}
  if !h.allowed(ctx,digest,false){w.WriteHeader(403);return}
 }
 p.CSRF=csrf;var b bytes.Buffer;if layout.Execute(&b,p)!=nil{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(code);w.Write(b.Bytes())
}
