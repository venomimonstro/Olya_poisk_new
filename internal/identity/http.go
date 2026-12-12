package identity

import (
 "bytes"
 "context"
 "crypto/subtle"
 "errors"
 "html/template"
 "mime"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const sessionCookie="__Host-oly_session"
const csrfCookie="__Host-oly_csrf"

type Authenticator interface{
 Request(context.Context,string,Mailer)(string,error)
 Verify(context.Context,string,string)(Session,error)
 Authenticate(context.Context,string)(string,error)
 Logout(context.Context,string)error
}
type Handler struct{auth Authenticator;mail Mailer;origin string;slots chan struct{}}
func NewHandler(a Authenticator,m Mailer,origin string,parallel int)(*Handler,error){
 n,e:=registry.Normalize(origin)
 if e!=nil||n!=origin+"/"||!strings.HasPrefix(origin,"https://")||a==nil||m==nil||parallel<1||parallel>16{return nil,ErrDenied}
 u,e:=url.Parse(origin);if e!=nil||u.Hostname()==""||u.Port()!=""||u.Path!=""||u.RawQuery!=""||u.Fragment!=""{return nil,ErrDenied}
 return &Handler{a,m,origin,make(chan struct{},parallel)},nil
}
type SecurityBackend interface{SecurityOverview(context.Context,string)(SecurityView,error);RevokeSessions(context.Context,string,string)(bool,error)}
type page struct{CSRF,Challenge,Message,Account string;Security *SecurityView}
var tpl=template.Must(template.New("login").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>Вход и регистрация — AIONET ID</title><link rel="icon" type="image/svg+xml" href="/favicon.svg"><link rel="stylesheet" href="/auth.css"></head><body><main><a class="brand" href="/">AIONET</a><h1>{{if .Account}}Ваш аккаунт{{else if .Challenge}}Подтвердите почту{{else}}Вход и регистрация{{end}}</h1>{{if not .Account}}{{if not .Challenge}}<p>Введите email. Если аккаунта ещё нет, он будет создан после подтверждения почты. Пароль не нужен.</p>{{end}}{{end}}{{if .Message}}<p role="status">{{.Message}}</p>{{end}}{{if .Account}}<p>Вы вошли в AIONET ID.</p><p><a href="/">Перейти к поиску</a> · <a href="/account">Безопасность аккаунта</a></p>{{end}}{{if .Security}}<h2>Безопасность аккаунта</h2><p>{{.Security.Email}}</p><h3>Активные сессии</h3>{{range .Security.Sessions}}<div><p>{{if .Current}}Текущая сессия{{else}}Другая сессия{{end}} · {{.Created.Format "02.01.2006 15:04 MST"}}<br>Активность: {{.Seen.Format "02.01.2006 15:04 MST"}} · до {{.Expires.Format "02.01.2006 15:04 MST"}}</p><form method="post" action="/auth/revoke-session"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="target" value="{{.ID}}"><button>Завершить</button></form></div>{{end}}<form method="post" action="/auth/revoke-session"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="target" value="others"><button>Завершить все другие сессии</button></form><h3>Последние события</h3>{{range .Security.Events}}<p>{{if eq .Action "session_created"}}Создание сессии{{else}}Завершение сессии{{end}} · {{.At.Format "02.01.2006 15:04 MST"}}</p>{{else}}<p>Нет записей.</p>{{end}}{{else if .Account}}<p>Ваша сессия активна.</p>{{else if .Challenge}}<form method="post" action="/auth/verify"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="challenge" value="{{.Challenge}}"><label for="code">Код из письма</label><input id="code" name="code" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{8}" maxlength="8" required><button>Подтвердить и войти</button></form><p>Код действует 5 минут. Не пришло письмо? Проверьте папку «Спам» или запросите новый код через 60 секунд.</p><a href="/login">Запросить новый код / изменить адрес</a>{{else}}<form method="post" action="/auth/request"><input type="hidden" name="csrf" value="{{.CSRF}}"><label for="email">Электронная почта</label><input id="email" name="email" type="email" autocomplete="email" maxlength="254" required><button>Получить код</button></form>{{end}}{{if .Account}}<div class="actions"><form method="post" action="/auth/session"><input type="hidden" name="csrf" value="{{.CSRF}}"><button>Проверить сессию</button></form><form method="post" action="/auth/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button>Выйти</button></form></div>{{end}}<a href="/">Вернуться к поиску</a></main></body></html>`))
const css=`*{box-sizing:border-box}body{margin:0;background:#f5f6f8;color:#20242b;font:16px/1.5 system-ui,sans-serif}main{max-width:460px;margin:12vh auto;padding:32px;background:#fff;border:1px solid #e0e2e7;border-radius:16px}.brand{display:inline-block;font-weight:800;font-size:22px;text-decoration:none;margin-bottom:16px}h1{font-size:30px;line-height:1.2;margin:0 0 16px}form{display:flex;flex-direction:column;gap:12px;margin:16px 0}input,button{padding:12px;border:1px solid #b8bdc6;border-radius:8px;font:inherit}button{background:#225dc5;color:white;cursor:pointer}.actions{display:flex;gap:8px;flex-wrap:wrap}.actions button{background:#eef1f6;color:#24272b}a{color:#174ea6}@media(max-width:520px){main{margin:16px;padding:24px}}`

func onlyCookie(r *http.Request,name string)(string,bool){
 value:="";count:=0
 for _,c:=range r.Cookies(){if c.Name==name{value=c.Value;count++}}
 return value,count==1&&value!=""
}
func setCookie(w http.ResponseWriter,name,value string,seconds int){
 http.SetCookie(w,&http.Cookie{Name:name,Value:value,Path:"/",Secure:true,HttpOnly:true,SameSite:http.SameSiteStrictMode,MaxAge:seconds})
}
func csrf(w http.ResponseWriter,r *http.Request)(string,error){
 if value,ok:=onlyCookie(r,csrfCookie);ok{if _,e:=SessionDigest(value);e==nil{return value,nil}}
 token,_,e:=NewSession();if e!=nil{return "",e};setCookie(w,csrfCookie,token,3600);return token,nil
}
func form(r *http.Request,keys ...string)bool{
 if len(r.PostForm)!=len(keys){return false}
 for _,k:=range keys{if len(r.PostForm[k])!=1{return false}}
 return true
}
func(h *Handler) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Permissions-Policy","camera=(), microphone=(), geolocation=()")
 w.Header().Set("X-Frame-Options","DENY")
 if r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(400);return}
 if r.Method==http.MethodGet{
  switch r.URL.Path{
  case "/auth.css":w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write([]byte(css));return
  case "/account":
   backend,ok:=h.auth.(SecurityBackend);if !ok{w.WriteHeader(404);return}
   session,ok:=onlyCookie(r,sessionCookie);if !ok{http.Redirect(w,r,"/login",303);return}
   select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
   ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
   v,e:=backend.SecurityOverview(ctx,session);if e!=nil{if errors.Is(e,ErrDenied){http.Redirect(w,r,"/login",303)}else{w.WriteHeader(503)};return}
   token,e:=csrf(w,r);if e!=nil{w.WriteHeader(503);return};h.render(w,200,page{CSRF:token,Account:"active",Security:&v});return
  case "/", "/login":
   token,e:=csrf(w,r);if e!=nil{w.WriteHeader(503);return}
   p:=page{CSRF:token}
   if session,ok:=onlyCookie(r,sessionCookie);ok{
    select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
    account,clear,err:=resumeSession(r.Context(),session,h.auth.Authenticate)
    if err!=nil{p.Message="Не удалось проверить сессию. Повторите попытку.";h.render(w,503,p);return}
    if clear{setCookie(w,sessionCookie,"",-1)}else{p.Account=account}
   }
   h.render(w,200,p);return
  default:http.NotFound(w,r);return
  }
 }
 if r.Method!=http.MethodPost{w.WriteHeader(405);return}
 if len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=h.origin{w.WriteHeader(403);return}
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if len(r.Header.Values("Content-Type"))!=1||e!=nil||media!="application/x-www-form-urlencoded"||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(415);return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 r.Body=http.MaxBytesReader(w,r.Body,2048)
 if e=r.ParseForm();e!=nil{w.WriteHeader(400);return}
 token,ok:=onlyCookie(r,csrfCookie)
 if !ok||len(r.PostForm["csrf"])!=1||subtle.ConstantTimeCompare([]byte(token),[]byte(r.PostForm.Get("csrf")))!=1{w.WriteHeader(403);return}
 if _,e=SessionDigest(token);e!=nil{w.WriteHeader(403);return}
 p:=page{CSRF:token}
 ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
 session,_:=onlyCookie(r,sessionCookie)
 switch r.URL.Path{
 case "/auth/request":
  if !form(r,"csrf","email"){w.WriteHeader(400);return}
  email,e:=NormalizeEmail(r.PostForm.Get("email"));if e!=nil{p.Message="Введите корректный адрес электронной почты.";h.render(w,400,p);return}
  id,e:=h.auth.Request(ctx,email,h.mail)
  if e!=nil{
   p.Message="Не удалось отправить код. Повторите попытку позднее."
   status:=503;if errors.Is(e,ErrRate){status=429;p.Message="Лимит отправки кода. Повторите не раньше чем через минуту; при исчерпании суточного лимита — завтра.";w.Header().Set("Retry-After","60")}
   h.render(w,status,p);return
  }
  if !noncePattern.MatchString(id){w.WriteHeader(503);return}
  p.Challenge=id;p.Message="Код отправлен. Введите восемь цифр из письма.";h.render(w,200,p)
 case "/auth/verify":
  if !form(r,"csrf","challenge","code"){w.WriteHeader(400);return}
  id,code:=r.PostForm.Get("challenge"),r.PostForm.Get("code")
  if !noncePattern.MatchString(id)||!codePattern.MatchString(code){w.WriteHeader(400);return}
  fresh,_,e:=NewSession();if e!=nil{w.WriteHeader(503);return}
  s,e:=h.auth.Verify(ctx,id,code)
  if e!=nil{p.Message="Код неверный, истёк или исчерпан лимит попыток.";p.Challenge=id;status:=403;if !errors.Is(e,ErrDenied){status=503};h.render(w,status,p);return}
  if _,e=SessionDigest(s.Token);e!=nil||s.AccountID==""{w.WriteHeader(503);return}
  // Rotate CSRF after login, and replace any previous browser session.
  if session!=""&&session!=s.Token{if e=h.auth.Logout(ctx,session);e!=nil&&!errors.Is(e,ErrDenied){
   cleanup,stop:=context.WithTimeout(context.Background(),2*time.Second)
   _=h.auth.Logout(cleanup,s.Token);stop();w.WriteHeader(503);return
  }}
  setCookie(w,sessionCookie,s.Token,86400);setCookie(w,csrfCookie,fresh,3600)
  p.CSRF=fresh;p.Account=s.AccountID;p.Message="Почта подтверждена. Вы вошли в AIONET.";h.render(w,200,p)
 case "/auth/session":
  if !form(r,"csrf"){w.WriteHeader(400);return}
  account,e:=h.auth.Authenticate(ctx,session)
  if e!=nil{p.Message="Войдите в аккаунт.";status:=401;if !errors.Is(e,ErrDenied){status=503};h.render(w,status,p);return}
  p.Account=account;p.Message="Сессия активна.";h.render(w,200,p)
 case "/auth/revoke-session":
  backend,ok:=h.auth.(SecurityBackend);if !ok||!form(r,"csrf","target"){w.WriteHeader(400);return}
  current,e:=backend.RevokeSessions(ctx,session,r.PostForm.Get("target"));if e!=nil{w.WriteHeader(403);return}
  if current{setCookie(w,sessionCookie,"",-1);setCookie(w,csrfCookie,"",-1);http.Redirect(w,r,"/login",303)}else{http.Redirect(w,r,"/account",303)};return
 case "/auth/logout":
  if !form(r,"csrf"){w.WriteHeader(400);return}
  if session!=""{if e=h.auth.Logout(ctx,session);e!=nil&&!errors.Is(e,ErrDenied){w.WriteHeader(503);return}}
  setCookie(w,sessionCookie,"",-1);setCookie(w,csrfCookie,"",-1)
  http.Redirect(w,r,"/login",http.StatusSeeOther)
 default:http.NotFound(w,r)
 }
}
func(h *Handler) render(w http.ResponseWriter,status int,p page){
 var b bytes.Buffer
 if e:=tpl.Execute(&b,p);e!=nil{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(status);w.Write(b.Bytes())
}
