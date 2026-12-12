package sourceadmin

import (
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/hex"
 "encoding/json"
 "errors"
 "log"
 "syscall"
 _ "embed"
 "html/template"
 "mime"
 "net"
 "net/http"
 "net/http/httputil"
 "net/url"
 "strconv"
 "strings"
 "time"
)
type AdminBackend interface{
 List(context.Context,int64,int)([]Source,error)
 Import(context.Context,string,string)([]Imported,error)
 Policy(context.Context,int64,int64,bool,int,string)(int64,error)
 Seed(context.Context,int64,int64,string,string,string)(string,error)
 Queue(context.Context,int64)([]QueueItem,error)
 Audit(context.Context,int64)([]AuditItem,error)
 Seeds(context.Context,int64)([]SeedAudit,error)
 PendingReviews(context.Context,int64,int)([]Review,error)
 DecideReview(context.Context,int64,string,string)(string,error)
}
type Admin struct{store AdminBackend;host,origin,csrf string;password [32]byte;slots chan struct{};opsPath string; proxyHost,proxyOrigin string; chatProxy *httputil.ReverseProxy}
func NewAdmin(s AdminBackend,host,secret string)(*Admin,error){
 h,p,e:=net.SplitHostPort(host);port,pe:=strconv.Atoi(p)
 if s==nil||e!=nil||pe!=nil||port<1||port>65535||h!="127.0.0.1"||len(secret)<32||len(secret)>128||strings.TrimSpace(secret)!=secret{return nil,ErrInvalid}
 // Stable, domain-separated token derived from the high-entropy operator secret.
 // Exact Origin, Basic auth and constant-time comparison remain mandatory.
 mac:=hmac.New(sha256.New,[]byte(secret));mac.Write([]byte("aionet/sourceadmin/csrf/v2"))
 target,_:=url.Parse("http://127.0.0.1:8092")
 proxy:=httputil.NewSingleHostReverseProxy(target)
 proxy.Transport=&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:2*time.Second}).DialContext,ResponseHeaderTimeout:58*time.Second}
 proxy.ErrorHandler=func(w http.ResponseWriter,r *http.Request,e error){log.Printf("ai admin proxy unavailable: %v",e);http.Error(w,"Оля AI временно недоступна.",503)}
 return &Admin{store:s,host:host,origin:"http://"+host,csrf:hex.EncodeToString(mac.Sum(nil)),password:sha256.Sum256([]byte(secret)),slots:make(chan struct{},2),chatProxy:proxy},nil
}
// SetProxyOrigin enables exactly one explicitly configured HTTPS origin.
func(h *Admin) SetProxyOrigin(raw string) error {
 u,e:=url.Parse(raw)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Path!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||raw!="https://"+u.Host{return ErrInvalid}
 h.proxyHost=u.Host;h.proxyOrigin=raw;return nil
}
func(h *Admin) SetOpsSnapshot(path string){h.opsPath=path}
type adminPage struct{CSRF,Message,SearchURL string;Sources []Source;Selected *Source;Queue []QueueItem;Audit []AuditItem;Seeds []SeedAudit;Reviews []Review;Next,NextReview int64;Imported []Imported; Catalog *CatalogJob; Bulk []BulkResult; Contexts map[int64]SourceContext; Pages []PageContext; Passport *SitePassport; Quality []QualityRejection; QualityAvailable bool; Facts []StructuredFacts; FactsAvailable bool; IndexSummary *FunnelSnapshot; SourceQuery,SourceStatus,SourceFirst,SourceNext string}
//go:embed admin.css
var adminCSS string
//go:embed admin.js
var adminJS string
var adminLayout=template.Must(template.New("admin").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AIONET — Управление</title><link rel="stylesheet" href="/admin.css"><script defer src="/admin.js"></script></head><body><header><h1>AIONET <span>CONTROL CENTER</span></h1><p>Управление поисковой системой</p></header><main><p>Управление источниками, индексацией и интеграциями. Добавленные оператором сайты можно допустить и поставить в очередь одним действием.</p><nav><a href="/">Источники</a><a href="/#candidate-import">Импорт рейтинга</a><a href="/index-stats">Статистика индекса</a><a href="/maps-admin">Карты / 2ГИС</a><a href="/diagnostic-report">Отчёт диагностики</a><a href="/project">Аналитика проекта</a><a href="/project-settings">Настройки / скрипты</a><a href="/mail-settings">Почта / SMTP</a><a href="/status">Обзор</a><a href="/ranking">Ранжирование</a><a href="/ai-admin">Оля AI / Polza AI</a><a href="/ai-admin/history">Диалоги AI</a><a href="/reviews">Заявки Webmaster</a><a href="/ops">Инфраструктура</a><a href="/safety">Стоп-лист</a> <a href="{{.SearchURL}}" target="_blank" rel="noopener noreferrer">Открыть поиск</a></nav>{{if .Message}}<p class="notice" role="status">{{.Message}}</p>{{end}}
{{if .Selected}}{{$s:=.Selected}}<h2>{{$s.Origin}}</h2><p>ID {{$s.ID}} · версия {{$s.PolicyVersion}} · лимит {{$s.DiscoveryLimit}} · разрешён: {{$s.Allowed}} / индекс: {{$s.IndexApproved}}</p>
<form method="post" action="/policy"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="id" value="{{$s.ID}}"><input type="hidden" name="version" value="{{$s.PolicyVersion}}"><label>Лимит <input type="number" name="limit" min="1" max="10000" value="{{$s.DiscoveryLimit}}" required></label><label>Основание <input name="reason" maxlength="1024" value="Проверено оператором" required></label><label><input type="checkbox" name="reviewed" value="yes">Сайт проверен, обход и индексирование разрешены</label><button name="action" value="approve">Разрешить и запустить индексирование</button><button name="action" value="revoke">Заблокировать сайт / исключить из выдачи</button></form>
{{if and $s.Allowed $s.IndexApproved}}<h3>Добавить задание</h3><form method="post" action="/seed"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="id" value="{{$s.ID}}"><input type="hidden" name="version" value="{{$s.PolicyVersion}}"><label>URL <input name="url" type="url" value="{{$s.Origin}}/" maxlength="1024" required></label><label>Тип <select name="kind"><option value="page">HTML</option><option value="sitemap">Sitemap XML / XML.GZ</option></select></label><label>Основание <input name="reason" maxlength="1024" required></label><button>В очередь</button></form>{{end}}
{{with index .Contexts $s.ID}}<p>Предполагаемая категория: <strong>{{.Category}}</strong> · география: <strong>{{.Region}}</strong> · выборка: {{.Sample}} стр.</p>{{end}}<h3>Цифровой паспорт сайта</h3>{{with .Passport}}{{if .Sample}}<p>Выборка: {{.Sample}} страниц · профилированных: {{.Profiled}} · уникальных текстов: {{.Unique}} · признаков низкого качества: {{.Warnings}}.</p><p>CMS: {{.CMS}} · письменность: {{.Script}} · среднее количество токенов: {{.AvgTokens}}.</p><p>Товары: {{.Products}} · статьи: {{.Articles}} · услуги и локальный бизнес: {{.Services}} · тип не определён: {{.Unknown}}.</p><p>Показатели диагностические, не являются автоматическим решением о блокировке.</p>{{else}}<p>Ожидается первая публикация.</p>{{end}}{{else}}<p>Паспорт временно недоступен.</p>{{end}}<h3>Исключённые фильтром качества (до 50)</h3>{{if .QualityAvailable}}<table><tr><th>URL</th><th>Причина</th><th>Обнаружено (UTC)</th><th>Следующая проверка (UTC)</th></tr>{{range .Quality}}<tr><td>{{.URL}}</td><td>{{.Reason}}</td><td>{{.Observed.UTC.Format "02.01.2006 15:04"}}</td><td>{{.NextCheck.UTC.Format "02.01.2006 15:04"}}</td></tr>{{else}}<tr><td colspan="4">Нет зарегистрированных отказов фильтра. Это не гарантия качества всех страниц.</td></tr>{{end}}</table>{{else}}<p>Диагностика временно недоступна.</p>{{end}}<h3>Структурированные данные (до 50 страниц)</h3>{{if .FactsAvailable}}<p>Данные последней опубликованной ревизии со слов владельца сайта. Цена может быть устаревшей.</p><table><tr><th>URL</th><th>Товар / бренд / модель</th><th>Цена и наличие</th><th>Организация / адрес</th><th>Услуга / дата статьи</th></tr>{{range .Facts}}<tr><td>{{.URL}}</td><td>{{.Product}} {{.Brand}} {{.Model}}</td><td>{{.Price}} {{.Currency}} {{.Availability}}</td><td>{{.Organization}} {{.Address}}</td><td>{{.Service}} {{.Published}}</td></tr>{{else}}<tr><td colspan="5">Нет извлечённых данных.</td></tr>{{end}}</table>{{else}}<p>Диагностика временно недоступна.</p>{{end}}<h3>Опубликованные страницы (до 50)</h3><table><tr><th>URL / Title</th><th>Категория</th><th>Географический признак</th></tr>{{range .Pages}}<tr><td>{{.URL}}<br>{{.Title}}</td><td>{{.Category}}</td><td>{{.Region}}</td></tr>{{else}}<tr><td colspan="3">Нет доступных данных классификации.</td></tr>{{end}}</table><h3>Состояние очереди</h3><table border="1"><tr><th>Состояние</th><th>Тип</th><th>Количество</th><th>Ближайший due_at</th></tr>{{range .Queue}}<tr><td>{{.State}}</td><td>{{.Kind}}</td><td>{{.Count}}</td><td>{{.Earliest}}</td></tr>{{else}}<tr><td colspan="4">Нет заданий</td></tr>{{end}}</table>
<h3>История политики (последние 50)</h3>{{range .Audit}}<p>{{.At}} · {{.Actor}} · {{.Action}} · {{.Before}} → {{.After}} · {{.Reason}}</p>{{end}}<h3>История ручных заданий (последние 50)</h3>{{range .Seeds}}<p>{{.At}} · {{.Kind}} · job {{.JobID}} · {{.Actor}} · {{.Reason}}</p>{{end}}
{{else}}<div class="page-heading"><h2>Источники поиска</h2><p>Импорт, управление доступом и очередь обхода.</p></div>{{with .IndexSummary}}<div class="tiles index-tiles"><section>Домены в базе обнаружения<strong>{{.Candidates}}</strong></section><section>Рабочий реестр<strong>{{.Sites}}</strong></section><section>Допущено<strong>{{.Approved}}</strong></section><section>Сайты с публикациями<strong>{{.PublishedSites}}</strong></section><section>Страницы в индексе<strong>{{.Pages}}</strong></section></div>{{if .Stale}}<p class="warn">Снимок устарел.</p>{{end}}{{else}}<p class="muted">Статистика индекса ещё не получена.</p>{{end}}<p><a href="/index-stats">Подробная статистика индекса и динамика</a></p><details class="catalog-panel" id="catalog-progress"><summary>Импорт из LiveInternet</summary><p><a href="/catalog-html">Загрузить сохранённые HTML-файлы рейтинга</a> — независимый пакетный импорт без запросов к LiveInternet.</p><p><a href="https://www.liveinternet.ru/rating/ru/#geo=ru;group=auto;" target="_blank" rel="noopener noreferrer">Открыть рейтинг в браузере</a>. Если сервер получает 429, используйте уже загруженную страницу: сохраните список ссылок статистики, вставьте его в форму снимка или в массовый импорт. Не требуется повторно загружать страницу с VPS.</p><details><summary>Извлечение ссылок из открытой страницы</summary><p>В консоли браузера на открытой странице рейтинга выполните код ниже. Он только читает текущий DOM, не делает запросов и не меняет страницу. Скопируйте результат в форму снимка. Перейдите к следующей странице обычным способом.</p><pre>Array.from(new Set(Array.from(document.querySelectorAll('a[href]')).map(a=&gt;a.href).filter(v=&gt;{try{const u=new URL(v);return /^(www[12]?\.)?liveinternet\.ru$/.test(u.hostname)&amp;&amp;u.pathname.startsWith('/stat/')}catch{return false}}))).join('\n')</pre></details><h2>Импорт рейтингов сайтов России</h2><form method="post" action="/catalog"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>Ссылка <input name="rating" value="{{if .Catalog}}{{.Catalog.RatingURL}}{{else}}https://www.liveinternet.ru/rating/ru/#geo=ru;{{end}}" required></label><label>Сайтов <input name="count" type="number" min="1" max="30000" value="1000" required></label><button>Запустить импорт</button></form><p>Новые источники регистрируются без разрешения индексации. При HTTP 429 серверный импорт требует возобновления после срока ограничения. Для немедленного импорта доступен разбор сохранённых HTML-файлов. Каталог не подменяется.</p>{{if .Catalog}}<p>Статус: {{.Catalog.State}} · источник: {{if .Catalog.Provider}}{{.Catalog.Provider}}{{else}}liveinternet{{end}} · категория: {{if .Catalog.Group}}{{.Catalog.Group}}{{else}}Все сайты{{end}} · период: {{.Catalog.Period}} · следующая страница: {{.Catalog.Page}} · найдено: {{.Catalog.Found}} / {{.Catalog.Limit}} · новых: {{.Catalog.Added}} · существующих: {{.Catalog.Existing}} · повторов: {{.Catalog.Skipped}}. {{.Catalog.Message}}{{if not .Catalog.RetryAt.IsZero}} Следующая допустимая попытка (UTC): {{.Catalog.RetryAt.Format "2006-01-02 15:04:05"}}{{end}}</p><form method="post" action="/catalog-control"><input type="hidden" name="csrf" value="{{.CSRF}}"><button name="action" value="retry">Возобновить после паузы</button><button name="action" value="cancel">Отменить задание</button></form>{{if and (ne .Catalog.State "done") (ne .Catalog.State "cancelled")}}<h3>Импорт сохранённой страницы LiveInternet</h3><p>Вставьте ссылки «Статистика сайта» или проверенные адреса сайтов, по одному в строке. Можно вставить HTML фрагмент рейтинга. Сетевых запросов не выполняется.</p><form method="post" action="/catalog-snapshot"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>Страница <input name="page" type="number" value="{{.Catalog.Page}}" min="1" max="2000" required></label><label>Ссылки или HTML<textarea name="snapshot" rows="8" cols="55" maxlength="24000" required></textarea></label><button>Импортировать страницу</button></form>{{end}}{{end}}</details><section class="import-panel" id="candidate-import"><h2>Импорт рейтинга LiveInternet</h2><p class="muted">Файлы до 1 000 000 строк. Домены попадают в очередь автоматической проверки, а не напрямую в выдачу. Поддерживаются .ru, .su, .рф в Punycode. Повтор безопасен.</p><form id="rating-import-form" method="post" action="/candidate-import"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>TXT-файл доменов<input id="rating-file" type="file" accept=".txt,text/plain" required></label><button id="rating-start">Начать / продолжить</button><button type="button" id="rating-pause">Пауза</button></form><progress id="rating-progress" value="0" max="1"></progress><p id="rating-state" role="status" aria-live="polite"></p></section><details class="catalog-panel"><summary>Ручной импорт проверенных сайтов</summary><section class="import-panel" id="mass-import"><h2>Массовый импорт сайтов</h2><p class="muted">До 100 000 адресов за запуск. Пакеты по 500 отправляются автоматически; держите вкладку открытой.</p><form method="post" action="/import" id="mass-import-form"><input type="hidden" name="csrf" value="{{.CSRF}}"><label class="import-input">Домены или адреса сайтов, по одному в строке<textarea name="origins" rows="7" cols="55" placeholder="example.org" required></textarea></label><label class="import-file" hidden>Или загрузить TXT (UTF-8, до 52 МиБ)<input type="file" id="import-file" accept=".txt,text/plain"></label><label>Лимит страниц на сайт <input type="number" name="limit" min="1" max="10000" value="500" required></label><label>Основание <input name="reason" maxlength="1024" value="Добавлено оператором; допуск проверен" required></label><label class="check"><input type="checkbox" name="reviewed" value="yes"> Допустить новые сайты к обходу и индексации (подтверждаю права и ограничения)</label><div class="import-actions"><button id="import-start">Добавить сайты</button><button type="button" id="import-pause" hidden>Приостановить</button><button type="button" id="import-resume" hidden>Продолжить</button><button type="button" id="import-edit" hidden>Исправить остаток</button></div></form><div id="import-report" hidden><div class="import-progress"><progress id="import-progress" value="0" max="1"></progress><strong id="import-percent">0%</strong></div><p id="import-state" role="status" aria-live="polite"></p><div class="import-stats" id="import-stats"></div><p class="muted" id="import-note"></p></div><noscript><p>Без JavaScript доступен обычный импорт до 10 000 адресов, максимум 256 КиБ.</p></noscript></section></details>
{{if .Bulk}}<section><h2>Результаты массовой операции</h2><table><tr><th>Сайт</th><th>Результат</th></tr>{{range .Bulk}}<tr><td><a href="/source?id={{.ID}}">{{.ID}}</a> {{.Origin}}</td><td>{{.Status}}</td></tr>{{end}}</table></section>{{end}}
<div class="section-title"><h2>Источники</h2><span class="counter">{{len .Sources}} на странице</span></div><form class="global-source-filter" method="get" action="/"><label>Поиск по всему реестру<input name="q" value="{{.SourceQuery}}" placeholder="Например, avito.ru" maxlength="253"></label><label>Допуск<select name="status"><option value="">Все</option><option value="approved"{{if eq .SourceStatus "approved"}} selected{{end}}>Допущены</option><option value="blocked"{{if eq .SourceStatus "blocked"}} selected{{end}}>Не допущены</option></select></label><button>Найти</button><a href="/">Сбросить</a></form>{{if .Sources}}<form method="post" action="/bulk" class="bulk-form"><input type="hidden" name="csrf" value="{{.CSRF}}"><div class="bulk-tools"><label>Лимит заданий на сайт<input type="number" name="limit" min="1" max="10000" value="500" required></label><label>Основание<input name="reason" maxlength="1024" value="Проверено оператором" required></label><label><input type="checkbox" name="reviewed" value="yes">Подтверждаю проверку выбранных сайтов, включая ограничения и права на обход</label><button name="action" value="start_selected">Запустить выбранные</button><button name="action" value="block_selected">Заблокировать выбранные</button></div><div class="source-filters"><label>Поиск на странице<input id="source-filter" type="search" placeholder="Домен"></label><label>Статус<select id="status-filter"><option value="">Все</option><option value="yes">Допущены</option><option value="no">Не допущены</option></select></label><label>Категория<select id="category-filter"><option value="">Все</option></select></label><label>География<select id="region-filter"><option value="">Все</option></select></label><span id="selection-count" aria-live="polite"></span></div><table id="sources-table"><tr><th><input type="checkbox" id="select-visible" aria-label="Выбрать видимые сайты"></th><th>ID</th><th>Источник</th><th>Категория</th><th>География</th><th>Статус</th><th>Лимит</th></tr>{{range .Sources}}<tr data-origin="{{.Origin}}" data-category="{{with index $.Contexts .ID}}{{.Category}}{{else}}Не определена{{end}}" data-region="{{with index $.Contexts .ID}}{{.Region}}{{else}}Не определена{{end}}" data-approved="{{if and .Allowed .IndexApproved}}yes{{else}}no{{end}}"><td><input type="hidden" name="visible" value="{{.ID}}:{{.PolicyVersion}}"><input type="checkbox" name="selected" value="{{.ID}}:{{.PolicyVersion}}" aria-label="Выбрать {{.Origin}}"></td><td><a href="/source?id={{.ID}}">{{.ID}}</a></td><td><a href="/source?id={{.ID}}">{{.Origin}}</a></td>{{with index $.Contexts .ID}}<td>{{.Category}}</td><td>{{.Region}}</td>{{else}}<td>Не определена</td><td>Не определена</td>{{end}}<td>{{if and .Allowed .IndexApproved}}<span class="ok">Допущен</span>{{else}}<span class="warn">Не допущен</span>{{end}}</td><td>{{.DiscoveryLimit}}</td></tr>{{end}}</table></form>{{else}}<p>Источников пока нет.</p>{{end}}<p><a href="{{if .SourceFirst}}{{.SourceFirst}}{{else}}/{{end}}">Первая страница</a>{{if .SourceNext}} · <a href="{{.SourceNext}}">Следующие источники →</a>{{end}}</p>
<h2>Открытые заявки</h2>{{range .Reviews}}<p>{{.Origin}} · {{.RequestedAt}} · подтверждено: {{.Verified}}</p><form method="post" action="/review"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{.ID}}"><label>Решение <input name="reason" maxlength="512" required></label><button name="action" value="accepted">Принять после отдельного допуска</button><button name="action" value="rejected">Отклонить</button></form>{{end}}{{if .NextReview}}<a href="/reviews?after={{.NextReview}}">Следующие заявки</a>{{end}}{{end}}
</main></body></html>`))
func intParam(s string)(int64,error){n,e:=strconv.ParseInt(s,10,64);if e!=nil||n<0||strconv.FormatInt(n,10)!=s{return 0,ErrInvalid};return n,nil}
func formFields(r *http.Request,keys ...string)bool{
 if len(r.PostForm)!=len(keys){return false};for _,k:=range keys{if len(r.PostForm[k])!=1{return false}};return true
}
func(h *Admin) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","same-origin");w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
 peer,_,err:=net.SplitHostPort(r.RemoteAddr)
 ip:=net.ParseIP(peer)
 if err!=nil||ip==nil||!ip.IsLoopback()||(r.Host!=h.host&&(h.proxyHost==""||r.Host!=h.proxyHost))||r.URL.IsAbs()||r.URL.ForceQuery||len(r.Header.Values("Authorization"))>1{log.Printf("admin request boundary: method=%s path=%q loopback=%t host_allowed=%t absolute=%t",r.Method,r.URL.Path,ip!=nil&&ip.IsLoopback(),r.Host==h.host||h.proxyHost!=""&&r.Host==h.proxyHost,r.URL.IsAbs());http.Error(w,"Запрос отклонён: неверный адрес или прокси административной панели.",403);return}
 // Fetch metadata is advisory. Read-only navigation is allowed after
 // authentication; mutations require the exact configured Origin and CSRF.
 // Do not reject an otherwise valid IP-preview form on a browser hint.
 for _,header:=range []string{"Forwarded","X-Forwarded-For","X-Forwarded-Host","X-Forwarded-Proto","X-Real-IP","X-Aionet-Edge"}{if len(r.Header.Values(header))!=0{log.Printf("admin forbidden proxy header: %s",header);http.Error(w,"Запрос отклонён: неожиданный заголовок прокси.",403);return}}
 u,p,ok:=r.BasicAuth();digest:=sha256.Sum256([]byte(p))
 if !ok||len(p)>128||u!="operator"||subtle.ConstantTimeCompare(digest[:],h.password[:])!=1{w.Header().Set("WWW-Authenticate",`Basic realm="AIONET private operator"`);w.WriteHeader(401);return}
 if r.Method=="GET"&&(r.URL.Path=="/ai-admin"||r.URL.Path=="/ai-admin/history"||r.URL.Path=="/ai/style.css"){
  if h.chatProxy==nil{http.Error(w,"Оля AI временно недоступна.",503);return}
  w.Header().Del("Content-Security-Policy");h.chatProxy.ServeHTTP(w,r);return
 }
 if r.Method=="POST"&&(r.URL.Path=="/ai-admin"||r.URL.Path=="/ai-admin/history"){
  if h.chatProxy==nil{http.Error(w,"Оля AI временно недоступна.",503);return}
  w.Header().Del("Content-Security-Policy");h.chatProxy.ServeHTTP(w,r);return
 }
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 timeout:=8*time.Second;if r.Method=="POST"&&(r.URL.Path=="/bulk"||r.URL.Path=="/import"||r.URL.Path=="/candidate-import"||r.URL.Path=="/maps-admin"||r.URL.Path=="/catalog-html"){timeout=45*time.Second};ctx,cancel:=context.WithTimeout(r.Context(),timeout);defer cancel()
 searchURL:="http://127.0.0.1:8080/";if h.proxyOrigin!=""{if u,e:=url.Parse(h.proxyOrigin);e==nil{searchURL="http://"+u.Hostname()+"/"}}
 page:=adminPage{CSRF:h.csrf,SearchURL:searchURL}
 var e error
 if r.Method=="POST"{
  origin:=h.origin;if h.proxyHost!=""&&r.Host==h.proxyHost{origin=h.proxyOrigin}
  if r.URL.RawQuery!=""||r.URL.ForceQuery||len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=origin{http.Error(w,"Недопустимый источник формы. Откройте админку по настроенному HTTPS-адресу.",403);return}
  if r.URL.Path=="/catalog-html"{h.importCatalogHTML(w,r,ctx);return}
  media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||media!="application/x-www-form-urlencoded"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return}
  bodyLimit:=int64(128<<10);if r.URL.Path=="/import"||r.URL.Path=="/candidate-import"||r.URL.Path=="/maps-admin"{bodyLimit=800<<10};r.Body=http.MaxBytesReader(w,r.Body,bodyLimit)
  if err:=r.ParseForm();err!=nil{log.Printf("admin form parse failure: path=%q",r.URL.Path);http.Error(w,"Не удалось прочитать форму. Проверьте размер и формат запроса.",400);return}
  if len(r.PostForm["csrf"])!=1{log.Printf("admin csrf missing or duplicated: path=%q",r.URL.Path);http.Error(w,"В форме отсутствует защитный токен. Откройте раздел Источники заново.",403);return}
  if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")),[]byte(h.csrf))!=1{log.Printf("admin csrf mismatch: path=%q",r.URL.Path);http.Error(w,"Токен прежней версии или другого пароля. Откройте админку заново (Ctrl+F5) один раз.",403);return}
  get:=r.PostForm.Get
  switch r.URL.Path{
  case "/mail-settings":
   h.saveMailSettings(w,r,ctx);return
  case "/project-settings":
   h.saveProject(w,r,ctx);return
  case "/ranking":
   h.saveRanking(w,r,ctx);return
  case "/safety":
   if !formFields(r,"csrf","hosts","reason","reviewed")||get("reviewed")!="yes"{w.WriteHeader(400);return}
   writer,ok:=h.store.(SafetyWriter);if !ok{w.WriteHeader(503);return}
   if _,err:=writer.BlockHosts(ctx,get("hosts"),get("reason"));err!=nil{if errors.Is(err,ErrInvalid){http.Error(w,"Некорректные домены или основание.",400)}else{http.Error(w,"Стоп-лист не обновлён. Проверьте журнал БД.",503)};return}
   http.Redirect(w,r,"/safety",303);return
  case "/check-form":
   if !formFields(r,"csrf"){w.WriteHeader(400);return};w.WriteHeader(204);return
  case "/catalog":
   if !formFields(r,"csrf","rating","count"){w.WriteHeader(400);return}
   count,err:=intParam(get("count"));if err!=nil||count<1||count>30000{w.WriteHeader(400);return}
   if err=startCatalog(catalogDir,get("rating"),int(count));err!=nil{
    switch{
    case errors.Is(err,ErrInvalid):http.Error(w,"Некорректная ссылка рейтинга, параметры или файл состояния.",400)
    case errors.Is(err,errCatalogQueued):http.Redirect(w,r,"/#catalog-progress",303)
    case errors.Is(err,syscall.EWOULDBLOCK):http.Error(w,"Импортёр сейчас сохраняет страницу. Повторите через несколько секунд.",409)
    default:log.Printf("catalog start: %v",err);http.Error(w,"Ошибка записи состояния импортёра. Проверьте права /var/lib/oly-catalog и настройки systemd.",503)
    };return
   }
   http.Redirect(w,r,"/",303);return
  case "/catalog-control":
   if !formFields(r,"csrf","action"){w.WriteHeader(400);return}
   if err=controlCatalog(catalogDir,get("action"));err!=nil{log.Printf("catalog control: %v",err);http.Error(w,"Не удалось изменить состояние импорта.",409);return}
   http.Redirect(w,r,"/",303);return
  case "/catalog-snapshot":
   if !formFields(r,"csrf","page","snapshot"){w.WriteHeader(400);return}
   n,err:=intParam(get("page"));if err!=nil||n<1||n>2000{w.WriteHeader(400);return}
   if err=importCatalogSnapshot(ctx,h.store,catalogDir,int(n),get("snapshot"));err!=nil{log.Printf("catalog snapshot: %v",err);http.Error(w,"Не удалось импортировать снимок. Проверьте ссылки, номер страницы и отсутствие повтора.",409);return}
   http.Redirect(w,r,"/",303);return
  case "/maps-admin":
   h.mapsOperation(w,r,ctx);return
  case "/candidate-import":
   h.importRatingCandidates(w,r,ctx);return
  case "/import":
   if !(formFields(r,"csrf","origins","reason")||formFields(r,"csrf","origins","reason","limit")||formFields(r,"csrf","origins","reason","limit","reviewed")){w.WriteHeader(400);return}
   limit:=int64(500)
   if get("limit")!=""{var er error;limit,er=intParam(get("limit"));if er!=nil||limit<1||limit>10000{w.WriteHeader(400);return}}
   if get("reviewed")!=""&&get("reviewed")!="yes"{w.WriteHeader(400);return}
   if get("reviewed")=="yes"{
    if batch,ok:=h.store.(MassImporter);ok{page.Imported,page.Bulk,e=batch.ImportReviewed(ctx,get("origins"),get("reason"),int(limit))}else{page.Imported,e=h.store.Import(ctx,get("origins"),get("reason"));if e==nil{page.Bulk=activateImported(ctx,h.store,page.Imported,int(limit),get("reason"))}}
   }else{page.Imported,e=h.store.Import(ctx,get("origins"),get("reason"))}
   if e!=nil{
    log.Printf("admin import failed: %v",e)
    http.Error(w,"Пакет не подтверждён. Проверьте адреса, ёмкость реестра или журнал сервера. Повторный импорт сохраняет прежние политики.",409);return
   }
   summary:=summarizeImport(page.Imported,page.Bulk)
   if r.Header.Get("Accept")=="application/json"{
    w.Header().Set("Content-Type","application/json; charset=utf-8");_ = json.NewEncoder(w).Encode(summary);return
   }
   page.Message=summary.Message()
   page.Imported=nil;page.Bulk=nil
  case "/bulk":
   items,action,limit,reason,err:=parseBulk(r.PostForm)
   if err!=nil{http.Error(w,"Выберите сайты, допустимый лимит и подтвердите проверку перед запуском.",400);return}
   page.Bulk=runBulk(ctx,h.store,items,action,limit,reason)
   page.Message="Массовая операция обработана. Результат по каждому сайту ниже."
  case "/policy":
   action:=get("action");reviewed:=get("reviewed")=="yes"
   if !(formFields(r,"csrf","id","version","limit","reason","action")||formFields(r,"csrf","id","version","limit","reason","action","reviewed"))||action!="approve"&&action!="revoke"{http.Error(w,"Некорректные поля операции.",400);return}
   if action=="approve"&&!reviewed{http.Error(w,"Подтвердите проверку сайта перед запуском.",400);return}
   id,e1:=intParam(get("id"));v,e2:=intParam(get("version"));l,e3:=intParam(get("limit"));if e1!=nil||e2!=nil||e3!=nil||id<1||v<1||l<1||l>10000{w.WriteHeader(400);return}
   if action=="approve"{
    result:=activateSource(ctx,h.store,sourceVersion{id,v},int(l),get("reason"))
    page.Bulk=[]BulkResult{result};page.Message=result.Status
   }else{_,e=h.store.Policy(ctx,id,v,false,int(l),get("reason"));if e==nil{http.Redirect(w,r,"/source?id="+strconv.FormatInt(id,10),303);return}}
  case "/seed":
   if !formFields(r,"csrf","id","version","url","kind","reason"){w.WriteHeader(400);return}
   id,e1:=intParam(get("id"));v,e2:=intParam(get("version"));if e1!=nil||e2!=nil||id<1||v<1{w.WriteHeader(400);return}
   var state string;state,e=h.store.Seed(ctx,id,v,get("url"),get("kind"),get("reason"));page.Message="Результат постановки в очередь: "+state
  case "/review":
   if !formFields(r,"csrf","id","action","reason"){w.WriteHeader(400);return}
   id,err:=intParam(get("id"));if err!=nil||id<1{w.WriteHeader(400);return}
   var state string;state,e=h.store.DecideReview(ctx,id,get("action"),get("reason"));page.Message="Результат модерации: "+state
  default:w.WriteHeader(404);return
  }
  if e!=nil{log.Printf("admin operation %s: %v",r.URL.Path,e);http.Error(w,"Операция не выполнена: проверьте адреса, лимиты и актуальность версии источника. Подробности в журнале oly-source-admin.",409);return}
  if r.URL.Path=="/seed"{http.Redirect(w,r,"/source?id="+get("id"),303);return}
  if r.URL.Path=="/review"{http.Redirect(w,r,"/reviews",303);return}
  page.Sources,e=h.store.List(ctx,0,200)
  if e!=nil{w.WriteHeader(503);return}
  if len(page.Sources)==200{page.Next=page.Sources[199].ID}
 }else if r.Method!="GET"{w.WriteHeader(405);return}
 if r.Method=="GET"{
  if len(r.URL.RawQuery)>128&&(r.URL.Path!="/safety"||len(r.URL.RawQuery)>1024){w.WriteHeader(400);return}
  q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil{w.WriteHeader(400);return}
  switch r.URL.Path{
  case "/diagnostic-report":
   if len(q)!=0{w.WriteHeader(400);return};serveDiagnosticReport(w);return
  case "/maps-admin":
   if len(q)!=0{w.WriteHeader(400);return};h.serveMapsAdmin(w,ctx);return
  case "/index-stats":
   if len(q)!=0{w.WriteHeader(400);return};h.serveIndexFunnel(w,ctx);return
  case "/project":
   days:=30;if len(q)!=0{if len(q)!=1||len(q["days"])!=1{w.WriteHeader(400);return};days,e=strconv.Atoi(q.Get("days"));if e!=nil||days!=7&&days!=30&&days!=90{w.WriteHeader(400);return}};h.serveProject(w,ctx,days);return
  case "/mail-settings":
   if len(q)!=0{w.WriteHeader(400);return};h.serveMailSettings(w,ctx,"");return
  case "/project-settings":
   if len(q)!=0{w.WriteHeader(400);return};h.serveProjectSettings(w,ctx);return
  case "/catalog-html":
   if len(q)!=0{w.WriteHeader(400);return};h.renderCatalogHTML(w,nil,"");return
  case "/admin.js":
   if len(q)!=0{w.WriteHeader(400);return};w.Header().Set("Content-Type","application/javascript; charset=utf-8");w.Write([]byte(adminJS));return
  case "/admin.css":
   if len(q)!=0{w.WriteHeader(400);return}
   w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write([]byte(adminCSS));return
  case "/ranking":
   if len(q)!=0{w.WriteHeader(400);return};h.serveRanking(w,ctx);return
  case "/status":
   if len(q)!=0{w.WriteHeader(400);return}
   h.serveOverview(w,ctx);return
  case "/safety":
   if len(q)>1||r.URL.ForceQuery||len(q)>0&&len(q["after"])!=1{w.WriteHeader(400);return};h.serveSafety(w,ctx,q.Get("after"));return
  case "/ops":
   if len(q)!=0||r.URL.ForceQuery{w.WriteHeader(400);return};if h.opsPath==""{w.WriteHeader(404);return};serveOps(w,h.opsPath);return
  case "/source":
   if len(q)!=1||len(q["id"])!=1{w.WriteHeader(400);return}
   id,err:=intParam(q.Get("id"));if err!=nil||id<1{w.WriteHeader(400);return}
   rows,err:=h.store.List(ctx,id-1,1);if err!=nil{w.WriteHeader(503);return};if len(rows)!=1||rows[0].ID!=id{w.WriteHeader(404);return}
   page.Selected=&rows[0];page.Queue,e=h.store.Queue(ctx,id);if e==nil{page.Audit,e=h.store.Audit(ctx,id)};if e==nil{page.Seeds,e=h.store.Seeds(ctx,id)}
  case "/","/reviews":
   var after int64
   for key,values:=range q{if len(values)!=1||(key!="after"&&(r.URL.Path!="/"||key!="q"&&key!="status")){w.WriteHeader(400);return}}
   if q.Has("after"){after,e=intParam(q.Get("after"));if e!=nil{w.WriteHeader(400);return}}
   if r.URL.Path=="/"{
    page.SourceQuery=strings.TrimSpace(strings.ToLower(q.Get("q")));page.SourceStatus=q.Get("status")
    if !validSourceFilter(page.SourceQuery,page.SourceStatus){w.WriteHeader(400);return}
    page.SourceFirst=sourceListURL(0,page.SourceQuery,page.SourceStatus)
    if page.SourceQuery!=""||page.SourceStatus!=""{s,ok:=h.store.(SourceFilterBackend);if !ok{w.WriteHeader(503);return};page.Sources,e=s.FilterSources(ctx,after,200,page.SourceQuery,page.SourceStatus)}else{page.Sources,e=h.store.List(ctx,after,200)}
    if len(page.Sources)==200{page.Next=page.Sources[199].ID;page.SourceNext=sourceListURL(page.Next,page.SourceQuery,page.SourceStatus)}
   }else{page.Reviews,e=h.store.PendingReviews(ctx,after,50);if len(page.Reviews)==50{page.NextReview=page.Reviews[49].ID}}

  default:w.WriteHeader(404);return
  }
 }
 if e!=nil{log.Printf("admin data operation %s: %v",r.URL.Path,e);http.Error(w,"Не удалось получить данные источника. Подробности в журнале oly-source-admin.",503);return}
 page.Contexts=map[int64]SourceContext{}
 if cs,ok:=h.store.(ContextBackend);ok{
  ids:=make([]int64,0,len(page.Sources)+1);for _,v:=range page.Sources{ids=append(ids,v.ID)};if page.Selected!=nil{ids=append(ids,page.Selected.ID)}
  child,stop:=context.WithTimeout(ctx,2*time.Second)
  if len(ids)>0{if values,err:=cs.Contexts(child,ids);err==nil{page.Contexts=values}else{log.Printf("source context unavailable: %v",err)}}
  if page.Selected!=nil{page.Pages,_=cs.PageContexts(child,page.Selected.ID)};stop()
 }
 if page.Selected!=nil{if ps,ok:=h.store.(PassportBackend);ok{child,stop:=context.WithTimeout(ctx,time.Second);v,err:=ps.Passport(child,page.Selected.ID);stop();if err==nil{page.Passport=&v}else{log.Printf("site passport unavailable: %v",err)}}}
 if page.Selected!=nil{if qs,ok:=h.store.(QualityBackend);ok{child,stop:=context.WithTimeout(ctx,time.Second);v,err:=qs.QualityRejections(child,page.Selected.ID);stop();if err==nil{page.Quality=v;page.QualityAvailable=true}else{log.Printf("source quality unavailable: %v",err)}}}
 if page.Selected!=nil{if fs,ok:=h.store.(FactsBackend);ok{child,stop:=context.WithTimeout(ctx,time.Second);v,err:=fs.StructuredFacts(child,page.Selected.ID);stop();if err==nil{page.Facts=v;page.FactsAvailable=true}else{log.Printf("source facts unavailable: %v",err)}}}
 if r.URL.Path=="/"{if s,ok:=h.store.(FunnelBackend);ok{child,stop:=context.WithTimeout(ctx,time.Second);p,_:=s.IndexFunnel(child);stop();page.IndexSummary=p.Current}}
 if j,err:=loadCatalog(catalogDir);err==nil{page.Catalog=&j}
 var b bytes.Buffer;if adminLayout.Execute(&b,page)!=nil||b.Len()>512<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
