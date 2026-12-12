package olychat
import(
 "bytes"
 "context"
 "database/sql"
 "errors"
 "unicode/utf8"
 _ "embed"
 "fmt"
 "log"
 "html/template"
 "mime"
 "net"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/ai"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
func validOrigin(s string)bool{
 u,e:=url.Parse(s);return e==nil&&u.Scheme=="https"&&u.Host!=""&&u.User==nil&&u.Path==""&&u.RawQuery==""&&!u.ForceQuery&&u.Fragment==""&&s=="https://"+u.Host
}
//go:embed chat.css
var css string
//go:embed chat.js
var chatJS string
//go:embed chat.html
var chatHTML string
//go:embed admin.html
var adminHTML string
var chatLayout=template.Must(template.New("chat").Parse(chatHTML))
var adminLayout=template.Must(template.New("admin").Parse(adminHTML))
type chatPage struct{CSRF,ID,Question,Message string;Dialogs []Dialog;Messages []ai.ChatMessage;Enabled,Registered,Blocked bool;Limit,Remaining int; Tier,Price,OrderState,Checkout string; PayEnabled bool; DisabledReason string}
type adminPage struct{CSRF,Message,ID string;Settings Settings;HasKey,History bool;Models []ai.ModelPrice;Dialogs []Dialog;Messages []ai.ChatMessage;Monthly,Per,Spent,Reserved,ProPrice string; BillingReady bool; FreeChoices,LiteChoices,ProChoices []modelChoice; CatalogStatus string; DraftEnabled bool; SaveFailed bool}
func render(w http.ResponseWriter,t *template.Template,p any,code int){
 var b bytes.Buffer
 if e:=t.Execute(&b,p);e!=nil||b.Len()>2<<20{http.Error(w,"Страница недоступна",500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(code);_,_=w.Write(b.Bytes())
}
func form(w http.ResponseWriter,r *http.Request,origin,csrf string)bool{
 if len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=origin||r.URL.RawQuery!=""||r.URL.ForceQuery{http.Error(w,"Неверный источник формы.",403);return false}
 typ,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if e!=nil||typ!="application/x-www-form-urlencoded"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return false}
 r.Body=http.MaxBytesReader(w,r.Body,64<<10)
 if r.ParseForm()!=nil||len(r.PostForm["csrf"])!=1||!equal(r.PostForm.Get("csrf"),csrf){http.Error(w,"Форма устарела. Обновите страницу.",403);return false}
 for _,v:=range r.PostForm{if len(v)!=1{w.WriteHeader(400);return false}}
 return true
}
func(a *App) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","same-origin")
 w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; script-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
 peer,_,e:=net.SplitHostPort(r.RemoteAddr);ip:=net.ParseIP(peer)
 if e!=nil||ip==nil||!ip.IsLoopback()||r.URL.IsAbs()||r.URL.ForceQuery||len(r.URL.RawQuery)>4096{w.WriteHeader(403);return}
 public:=r.Host==strings.TrimPrefix(a.Origin,"https://")
 admin:=r.Host==strings.TrimPrefix(a.AdminOrigin,"https://")
 if !public&&!admin{w.WriteHeader(403);return}
 if r.Method!="GET"&&r.Method!="POST"{w.WriteHeader(405);return}
 if r.URL.Path=="/ai/style.css"&&r.Method=="GET"&&r.URL.RawQuery==""{w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write([]byte(css));return}
 if (public||admin&&a.isAdmin(r))&&r.URL.Path=="/ai/chat.js"&&r.Method=="GET"&&r.URL.RawQuery==""{w.Header().Set("Content-Type","text/javascript; charset=utf-8");w.Write([]byte(chatJS));return}
 if admin&&(r.URL.Path=="/ai-admin"||r.URL.Path=="/ai-admin/history"){
  if !a.isAdmin(r){w.Header().Set("WWW-Authenticate",`Basic realm="AIONET private operator"`);w.WriteHeader(401);return}
  a.admin(w,r);return
 }
 if public&&r.URL.Path=="/ai/"&&r.Method=="GET"{target:="/ai";if r.URL.RawQuery!=""{target+="?"+r.URL.RawQuery};http.Redirect(w,r,target,303);return}
 if !public||r.URL.Path!="/ai"{w.WriteHeader(404);return}
 a.chat(w,r)
}
func(a *App) chat(w http.ResponseWriter,r *http.Request){
 ctx,cancel:=context.WithTimeout(r.Context(),125*time.Second);defer cancel();r=r.WithContext(ctx)
 v,e:=a.visitor(w,r);if e!=nil{http.Error(w,"Не удалось открыть чат. Обновите страницу.",503);return}
 p:=chatPage{CSRF:v.CSRF,Registered:v.Registered};code:=200
 if r.Method=="GET"{
  id,question,err:=chatDraft(r.URL.RawQuery)
  if err!=nil{p.Message="Не удалось прочитать параметры перехода. Начните новый диалог."}else{p.ID=id;p.Question=question}
 }else{
  if !form(w,r,a.Origin,v.CSRF){return}
  p.ID=r.PostForm.Get("id");p.Question=strings.TrimSpace(r.PostForm.Get("q"))
  switch r.PostForm.Get("action"){
  case "delete":
   if !idPattern.MatchString(p.ID){w.WriteHeader(400);return}
   if _,e=a.DB.ExecContext(ctx,"DELETE FROM ai.chat_dialogs WHERE id=$1 AND owner=$2",p.ID,v.Actor);e!=nil{w.WriteHeader(503);return}
   http.Redirect(w,r,"/ai",303);return
  case "buy_pro":
   if !v.Registered{w.WriteHeader(403);return};if _,e=a.DB.ExecContext(ctx,"SELECT ai.chat_create_pro($1)",v.Session);e!=nil{p.Message="Оплата пока недоступна или уже есть активный заказ.";code=409;break};http.Redirect(w,r,"/ai",303);return
  case "send":
   if r.PostForm.Get("consent")!="yes"{p.Message="Подтвердите обработку сообщения внешней AI-службой.";code=400;break}
   if p.ID!=""&&!idPattern.MatchString(p.ID){w.WriteHeader(400);return}
   id,err:=a.answer(ctx,v,p.ID,p.Question)
   if err==nil{http.Redirect(w,r,"/ai?id="+id,303);return}
   // Keep the original conversation ID and draft on failure; no phantom conversation.
   p.Message,code=chatFailure(err)
   if code==503{log.Print("olya_ai stage=send failed")}
  default:w.WriteHeader(400);return
  }
 }
 s,e:=a.settings(ctx);if e!=nil{w.WriteHeader(503);return};p.Enabled=s.Enabled&&!s.Paused&&s.Key!="";if !s.Enabled{p.DisabledReason="Оля AI отключена администратором."}else if s.Key==""{p.DisabledReason="API-ключ ещё не настроен."}else if s.Paused{p.DisabledReason="Оля AI временно недоступна. Попробуйте позже."};pro,order,e:=a.proStatus(ctx,v);if e!=nil{w.WriteHeader(503);return};tier:=s.Tier(v.Registered,pro);p.Tier=tier.Name;p.Limit=tier.Limit;p.Price=minorRub(s.PriceMinor);var ready bool;if e=a.DB.QueryRowContext(ctx,"SELECT ai.chat_payment_ready()").Scan(&ready);e!=nil{w.WriteHeader(503);return};p.PayEnabled=s.PayEnabled&&s.Enabled&&ready&&!pro;p.OrderState=order.State;p.Checkout=order.URL;if order.URL!=""{p.Price=minorRub(order.Amount)}
 p.Blocked,e=a.blocked(ctx,v);if e!=nil{w.WriteHeader(503);return}
 var used int
 if e=a.DB.QueryRowContext(ctx,"SELECT coalesce(max(used),0) FROM ai.chat_daily WHERE (actor=$1 OR actor=$2) AND day=(clock_timestamp() AT TIME ZONE 'UTC')::date",v.Actor,v.Bucket).Scan(&used);e!=nil{w.WriteHeader(503);return}
 p.Remaining=p.Limit-used;if p.Remaining<0{p.Remaining=0}
 p.Dialogs,e=a.dialogs(ctx,v.Actor);if e!=nil{w.WriteHeader(503);return}
 if p.ID!=""{p.Messages,e=a.messages(ctx,p.ID,v.Actor);if errors.Is(e,sql.ErrNoRows){p.ID="";if p.Message==""{p.Message="Диалог недоступен или срок хранения истёк. Начните новый диалог."}}else if e!=nil{w.WriteHeader(503);return}}
 render(w,chatLayout,p,code)
}
func parseRub(s string)(int64,error){
 // exact decimal roubles, maximum 6 fractional digits, no floating point.
 a,b,ok:=strings.Cut(s,".");if a==""||len(a)>7||len(b)>6||ok&&b==""{return 0,fmt.Errorf("amount")}
 for _,x:=range a+b{if x<'0'||x>'9'{return 0,fmt.Errorf("amount")}}
 whole,e:=strconv.ParseInt(a,10,64);if e!=nil{return 0,e}
 fraction,e:=strconv.ParseInt(b+strings.Repeat("0",6-len(b)),10,64);if e!=nil{return 0,e}
 return whole*1000000+fraction,nil
}
func rub(n int64)string{return fmt.Sprintf("%d.%06d",n/1000000,n%1000000)}
func(a *App) admin(w http.ResponseWriter,r *http.Request){
 ctx,cancel:=context.WithTimeout(r.Context(),55*time.Second);defer cancel()
 s,e:=a.settings(ctx);if e!=nil{http.Error(w,"Настройки недоступны",503);return}
 p:=adminPage{CSRF:a.adminCSRF,History:r.URL.Path=="/ai-admin/history"};code:=200
 if !p.History&&r.Method=="GET"&&r.URL.RawQuery=="catalog=csv"{rows,_:=a.models(ctx,false);if len(rows)==0{http.Error(w,"Каталог недоступен",503);return};var buf bytes.Buffer;if e=writeModelCSV(&buf,rows);e!=nil||buf.Len()>4<<20{w.WriteHeader(503);return};w.Header().Set("Content-Type","text/csv; charset=utf-8");w.Header().Set("Content-Disposition",`attachment; filename="polza-chat-models.csv"`);w.Write(buf.Bytes());return}
 if r.Method=="POST"{
  if !form(w,r,a.AdminOrigin,a.adminCSRF){return}
  f:=r.PostForm
  if p.History{
   e=a.moderate(ctx,f.Get("id"),f.Get("action"),strings.TrimSpace(f.Get("reason")))
   if e==nil{http.Redirect(w,r,"/ai-admin/history",303);return};p.Message="Не удалось выполнить операцию.";code=409
  }else{
   next:=s;key:=strings.TrimSpace(f.Get("api_key"));if key!=""{next.Key=key}
   next.Model=strings.TrimSpace(f.Get("model"));next.Prompt=f.Get("prompt")
   switch f.Get("action"){
   case "catalog":
    p.Models,p.CatalogStatus=a.models(ctx,true)
    if next.Model!=""{s.Model=next.Model};s.LiteModel=f.Get("lite_model");s.ProModel=f.Get("pro_model")
   case "check":
    // Authentication and public catalog loading are independent.
    checkModel:=next.Model;if checkModel==""{checkModel="openai/gpt-4o"}
    provider,err:=ai.NewPolza(next.Key,checkModel);available:="";if err==nil{available,err=provider.Balance(ctx)};p.Models,p.CatalogStatus=a.models(ctx,true)
    if err!=nil{p.Message="Связь не подтверждена: "+ai.SafeProviderReason(err);code=400}else{p.Message="API-ключ подтверждён. Доступно: "+available+" ₽. Для сохранения нового ключа введите его ещё раз."}
    // Never echo a supplied key, even on an error.
    if next.Model!=""{s.Model=next.Model};s.LiteModel=f.Get("lite_model");s.ProModel=f.Get("pro_model")
   case "save_prompt":
    if e=a.savePrompt(ctx,f.Get("prompt"));e!=nil{p.Message=e.Error();code=400;s.Prompt=f.Get("prompt")}else{http.Redirect(w,r,"/ai-admin",303);return}
   case "disable":
    // Stop new chat reservations even when the provider is unreachable or
    // the ledger has unresolved costs. Do not alter the shared AI ledger.
    if _,e=a.DB.ExecContext(ctx,"UPDATE ai.chat_settings SET enabled=false WHERE singleton");e!=nil{p.Message="Не удалось отключить AI. Проверьте журнал.";code=503;break};http.Redirect(w,r,"/ai-admin",303);return
   case "save","enable":
    next.Enabled=f.Get("enabled")=="yes"||f.Get("action")=="enable"
    p.DraftEnabled=next.Enabled
    guest,e1:=strconv.Atoi(f.Get("guest"));account,e2:=strconv.Atoi(f.Get("account"));monthly,e3:=parseRub(f.Get("monthly"));per,e4:=parseRub(f.Get("per"))
    next.Guest=guest;next.Account=account;next.Monthly=monthly;next.Per=per
    if err:=parseTierForm(f,&next);err!=nil{p.Message="Проверьте числовые настройки тарифов и цену PRO.";code=400;p.SaveFailed=true;break}
    if e1!=nil||e2!=nil||e3!=nil||e4!=nil{p.Message="Проверьте числовые параметры.";code=400;p.SaveFailed=true}else if e=a.settingsSave(ctx,next,f.Get("confirm")=="yes");e!=nil{p.Message="Настройки не сохранены: "+e.Error();code=409;p.SaveFailed=true;next.Key=s.Key;s=next}else{http.Redirect(w,r,"/ai-admin",303);return}
   default:w.WriteHeader(400);return
   }
  }
 }
 if !p.History{if p.CatalogStatus==""{p.Models,p.CatalogStatus=a.models(ctx,false)};p.FreeChoices=modelChoices(p.Models,s.Model,false);p.LiteChoices=modelChoices(p.Models,s.LiteModel,true);p.ProChoices=modelChoices(p.Models,s.ProModel,true)}
 if !p.SaveFailed{p.DraftEnabled=s.Enabled};p.HasKey=s.Key!="";s.Key="";p.Settings=s;p.ProPrice=minorRub(s.PriceMinor);if !p.History{_ = a.DB.QueryRowContext(ctx,"SELECT ai.chat_payment_ready()").Scan(&p.BillingReady)};p.Monthly=rub(s.Monthly);p.Per=rub(s.Per);p.Spent=rub(s.Spent);p.Reserved=rub(s.Reserved)
 if p.History{
  p.Dialogs,e=a.history(ctx);if e!=nil{w.WriteHeader(503);return}
  if id:=r.URL.Query().Get("id");id!=""{p.ID=id;p.Messages,e=a.messages(ctx,id,"");if e!=nil{w.WriteHeader(404);return}}
 }
 render(w,adminLayout,p,code)
}

func parseTierForm(f url.Values,s *Settings)error{
 s.LiteModel=strings.TrimSpace(f.Get("lite_model"));s.ProModel=strings.TrimSpace(f.Get("pro_model"));s.PayEnabled=f.Get("pay_enabled")=="yes"
 for _,v:=range []struct{k string;p *int}{{"pro_limit",&s.ProLimit},{"free_min",&s.FreeMin},{"free_max",&s.FreeMax},{"lite_min",&s.LiteMin},{"lite_max",&s.LiteMax},{"pro_min",&s.ProMin},{"pro_max",&s.ProMax}}{n,e:=strconv.Atoi(f.Get(v.k));if e!=nil{return e};*v.p=n};price,e:=parseRub(f.Get("pro_price"));if e!=nil||price%10000!=0||price<1000000||price>100000000000{return fmt.Errorf("price")};s.PriceMinor=int(price/10000);return nil
}

// A blank query is a normal click from the search home page. Never accept
// arbitrary parameters or use an untrusted URL as a redirect destination.
func chatDraft(raw string)(string,string,error){
 q,e:=url.ParseQuery(raw);if e!=nil{return "","",e}
 for k,v:=range q{if len(v)!=1||(k!="region"&&k!="id"&&k!="q"){return "","",fmt.Errorf("chat parameters")}}
 if region,ok:=q["region"];ok&&!search.ValidRegion(region[0]){return "","",fmt.Errorf("region")}
 id,question:=q.Get("id"),strings.TrimSpace(q.Get("q"))
 if id!=""&&(!idPattern.MatchString(id)||question!=""){return "","",fmt.Errorf("dialog")}
 if !utf8.ValidString(question)||len(question)>8000||utf8.RuneCountInString(question)>4000{return "","",fmt.Errorf("question")}
 return id,question,nil
}

func chatFailure(e error)(string,int){
 switch e{
 case errBlocked,errDaily,errBudgetLimit,errLimit,errBusy:return e.Error(),429
 case errQuestion,errDialog:return e.Error(),400
 case errDisabled,errBudgetPaused,errProvider,errEmpty,errAccounting,errProviderBalance:return e.Error(),503
 default:return "Не удалось сохранить или получить ответ. Администратор может проверить журнал AI.",503
 }
}
