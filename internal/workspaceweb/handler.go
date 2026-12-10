// Package workspaceweb renders the private AIONET workspace on the same
// HTTPS origin as AIONET ID. Database functions revalidate session scope.
package workspaceweb

import (
 "bytes"
 "context"
 "crypto/subtle"
 "errors"
 "html/template"
 "mime"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
 "github.com/venomimonstro/Olya_poisk_new/internal/webmaster"
)

const sessionName="__Host-oly_session"
const csrfName="__Host-oly_csrf"
var idPattern=regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
type Backend interface{
 Projects(context.Context,string)([]webmaster.Project,error)
 CreateProject(context.Context,string,string)(string,error)
 Properties(context.Context,string,string)([]webmaster.Property,error)
 Issue(context.Context,string,string,string,webmaster.Method)(webmaster.Issued,error)
 Verify(context.Context,string,string,string,webmaster.TXTResolver,webmaster.FileGetter)(string,error)
}
type SitemapRefresher interface{RequestSitemapRefresh(context.Context,string,string,string,string)(string,error)}
type SitemapReporter interface{Sitemaps(context.Context,string,string,string)([]webmaster.SitemapRow,error)}
type URLSubmitter interface{SubmitURL(context.Context,string,string,string,string,string)(string,error)}
type RecrawlRequester interface{RequestRecrawl(context.Context,string,string,string,string)(string,error)}
type SiteSEOReporter interface{SiteAudit(context.Context,string,string,string)(webmaster.SiteSEO,error)}
type DuplicateFinder interface{Duplicates(context.Context,string,string,string,string)(webmaster.DuplicateReport,error)}
type SEOAuditor interface{AuditURL(context.Context,string,string,string,string)(webmaster.SEOAudit,error)}
type URLInspector interface{InspectURL(context.Context,string,string,string,string)(webmaster.Inspection,error)}
type RegionBackend interface{PropertyRegions(context.Context,string,string)(map[string]string,error);SetPropertyRegion(context.Context,string,string,string,string)error}
type PropertyReset interface{ResetVerification(context.Context,string,string,string)error}
type BillingBackend interface{
 Billing(context.Context,string,string)(webmaster.BillingSettings,error)
 CreateBillingOrder(context.Context,string,string,string,int,int)(string,error)
}
type APISetup interface{
 APISettings(context.Context,string,string)(webmaster.APISettings,error)
 IssueAPIKey(context.Context,string,string,string,string)(string,error)
 RevokeAPIKey(context.Context,string,string,string)error
}
type TeamSetup interface{
 Team(context.Context,string,string)([]webmaster.Member,error)
 Invite(context.Context,string,string,string,string)(string,error)
 AcceptInvite(context.Context,string,string)(string,error)
 ChangeMember(context.Context,string,string,string,string)error
}
type TeamLifecycle interface{TeamLifecycle(context.Context,string,string)([]webmaster.PendingInvite,[]webmaster.TeamEvent,error);TransferStatus(context.Context,string,string)(*webmaster.Transfer,error);TeamAction(context.Context,string,string,string,string)error}
type CounterSetup interface{
 CreateCounter(context.Context,string,string,string)(string,error)
 RegisterMetricKey(context.Context,string,string,string,string,string)error
 CounterConfig(context.Context,string,string,string)(*webmaster.Counter,error)
}
type MetricLifecycle interface{
 SetMetricState(context.Context,string,string,string,string,string,bool)error
 MetricKeyReport(context.Context,string,string,string,int)([]webmaster.MetricTotal,error)
}
type SourceReviewBackend interface{
 RequestSourceReview(context.Context,string,string,string)(string,error)
 PropertyReviews(context.Context,string,string)(map[string]webmaster.PropertyReview,error)
}
type BacklinkBackend interface{Backlinks(context.Context,string,string,string)([]webmaster.Backlink,error)}
type Reporter interface{Report(context.Context,string,string,string,int)(webmaster.Report,error)}
type IntelligenceReporter interface{SiteIntelligence(context.Context,string,string,string,int)(webmaster.SiteIntelligence,error)}
type SyncManager interface{ManageSync(context.Context,string,string,string,string,string,string)(string,error);SyncStatus(context.Context,string,string,string)([]webmaster.SyncKeyStatus,error)}
type Handler struct{store Backend;origin string;dns webmaster.TXTResolver;slots chan struct{};metricsOrigin string;syncEnabled bool}
func(h *Handler) EnableSync(){h.syncEnabled=true}
func New(s Backend,origin string,dns webmaster.TXTResolver,n int)(*Handler,error){
 canonical,e:=registry.Normalize(origin)
 if s==nil||dns==nil||e!=nil||canonical!=origin+"/"||!strings.HasPrefix(origin,"https://")||n<1||n>8{return nil,errors.New("invalid workspace configuration")}
 return &Handler{store:s,origin:origin,dns:dns,slots:make(chan struct{},n)},nil
}
// NewWithMetrics validates the operator-selected public collector origin, not a user input.
func NewWithMetrics(s Backend,origin string,dns webmaster.TXTResolver,n int,metricsOrigin string)(*Handler,error){
 h,e:=New(s,origin,dns,n);if e!=nil{return nil,e}
 if metricsOrigin!=""{
  scope,e:=webmaster.ParseScope(metricsOrigin)
  if e!=nil||scope.Origin!=metricsOrigin||metricsOrigin==origin{return nil,errors.New("invalid separate metrics origin")}
  h.metricsOrigin=metricsOrigin
 }
 return h,nil
}
type view struct{
 CSRF,Project,Message,TXTName,Property string
 Period int
 Report *webmaster.Report
 SyncAllowed bool
 SyncToken string
 SyncKeys []webmaster.SyncKeyStatus
 Intelligence *webmaster.SiteIntelligence
 Counter *webmaster.Counter
 CounterSetup bool
 SourceReviews map[string]webmaster.PropertyReview
 ReviewAllowed bool
 Backlinks []webmaster.Backlink
 BacklinksAllowed bool
 MetricLifecycle bool
 MetricTotals []webmaster.MetricTotal
 MetricsSnippet string
 MetricsOrigin string
 TeamSetup bool
 APISetup bool
 BillingAllowed bool
 Billing webmaster.BillingSettings
 API webmaster.APISettings
 APIToken string
 Members []webmaster.Member
 PendingInvites []webmaster.PendingInvite
 TeamEvents []webmaster.TeamEvent
 Transfer *webmaster.Transfer
 TeamLifecycle bool
 Invitation string
 SitemapAllowed,SitemapPage,MapRefreshAllowed bool
 SitemapOrigin string
 Sitemaps []webmaster.SitemapRow
 SubmitAllowed bool
 RecrawlAllowed bool
 SiteSEOAllowed,SiteSEOPage bool
 SiteSEO *webmaster.SiteSEO
 DuplicateAllowed bool
 Duplicates *webmaster.DuplicateReport
 AuditAllowed bool
 Audit *webmaster.SEOAudit
 InspectAllowed bool
 Inspection *webmaster.Inspection
 PropertyReset bool
 ReportAllowed bool
 Owner bool
 Projects []webmaster.Project
 Properties []webmaster.Property
 RegionAllowed bool
 Regions []string
 PropertyRegions map[string]string
 Issued *webmaster.Issued
}
var layout=template.Must(template.New("workspace").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>AIONET Webmaster</title><link rel="stylesheet" href="/workspace/style.css"></head>
<body><header><a class="brand" href="/workspace">aionet<span> / Webmaster</span></a><a href="/account">Безопасность аккаунта</a><form method="post" action="/auth/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="secondary">Выйти</button></form></header>
<main><aside><h2>Проекты</h2>{{range .Projects}}<a class="project" href="/workspace?project={{.ID}}">{{.Name}}<small>{{.Role}}</small></a>{{else}}<p>Создайте первый проект.</p>{{end}}<form method="post" action="/workspace/create"><input type="hidden" name="csrf" value="{{.CSRF}}"><label for="name">Название проекта</label><input id="name" name="name" maxlength="160" required><button>Создать проект</button></form>{{if .TeamSetup}}<form method="post" action="/workspace/join"><input type="hidden" name="csrf" value="{{.CSRF}}"><label for="invite_token">Приглашение в проект</label><input id="invite_token" name="token" maxlength="43" autocomplete="off" required><button>Присоединиться</button></form>{{end}}</aside>
<section><h1>Управление сайтами</h1>{{if .Message}}<p class="notice" role="status">{{.Message}}</p>{{end}}
{{if .Project}}<div class="panel"><h2>Сайты проекта</h2>{{range .Properties}}<article><strong>{{.Origin}}</strong>{{if and .Verified $.ReportAllowed}}<a href="/workspace/report?project={{$.Project}}&amp;property={{.ID}}&amp;days=30">Отчёты</a>{{if $.SiteSEOAllowed}}<a href="/workspace/site-seo?project={{$.Project}}&amp;property={{.ID}}">SEO-аудит сайта</a>{{end}}{{if $.SitemapAllowed}}<a href="/workspace/sitemaps?project={{$.Project}}&amp;property={{.ID}}">Sitemap</a>{{end}}{{end}}<span class="{{if .Verified}}verified{{else}}muted{{end}}">{{if .Verified}}Владение подтверждено{{else}}Не подтверждено{{end}}</span>{{if .ExpiresAt}}<small>Срок: {{.ExpiresAt.Format "02.01.2006"}}</small>{{end}}{{if $.ReviewAllowed}}{{with index $.SourceReviews .ID}}<small>{{.SourceLabel}} · {{.DecisionLabel}}</small>{{if .RequestedAt}}<small>Заявка: {{.RequestedAt.Format "02.01.2006 15:04 MST"}}</small>{{end}}{{if .Note}}<p>{{.Note}}</p>{{end}}{{end}}{{if and $.Owner .Verified}}<form method="post" action="/workspace/source-review"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="property" value="{{.ID}}"><button class="secondary">Подать сайт на модерацию</button><small>Допуск к обходу не гарантирует индексацию.</small></form>{{end}}{{end}}{{if and $.Owner $.RegionAllowed .Verified}}{{$selected:=index $.PropertyRegions .ID}}<form method="post" action="/workspace/region"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="property" value="{{.ID}}"><label>Регион сайта<select name="region"><option value="">Автоматически</option>{{range $.Regions}}<option value="{{.}}"{{if eq . $selected}} selected{{end}}>{{.}}</option>{{end}}</select></label><button class="secondary">Сохранить регион</button><small>Действует при подтверждённом владении; не ограничивает общий индекс.</small></form>{{end}}{{if $.Owner}}<form method="post" action="/workspace/issue"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="origin" value="{{.Origin}}"><button class="secondary">Обновить DNS-подтверждение</button><small>Права действуют 30 дней после успешной проверки.</small></form>{{end}}{{if and $.Owner $.PropertyReset}}<form method="post" action="/workspace/reset-verification"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="property" value="{{.ID}}"><label><input type="checkbox" name="confirm" value="yes" required> Приостановить права на сайт и аннулировать ранее выданные токены</label><button class="secondary">Сбросить подтверждение</button><small>Потребуется новый DNS-токен. Сайт не удаляется из поиска.</small></form>{{end}}</article>{{else}}<p>В проекте ещё нет сайтов.</p>{{end}}</div>
{{if .BacklinksAllowed}}<div class="panel"><h2>Входящие ссылки</h2><p>Наблюдения из опубликованных документов за последние 30 дней, до 1001 записи и 50 источников. Это выборка, не полный граф ссылок.</p><div class="table-wrap"><table><thead><tr><th>Источник</th><th>Наблюдаемые страницы</th></tr></thead><tbody>{{range .Backlinks}}<tr><td>{{.Origin}}</td><td>{{.Pages}}{{if .Partial}} (выборка ограничена){{end}}</td></tr>{{else}}<tr><td colspan="2">Нет доступных наблюдений.</td></tr>{{end}}</tbody></table></div></div>{{end}}
{{if .SitemapPage}}<div class="panel"><h2>Карты сайта</h2><p><strong>{{.SitemapOrigin}}</strong> · Сохранённые задания: {{len .Sitemaps}} / 16</p><p>Текущий статус очереди и данные последнего успешного разбора показываются отдельно. Число записей может включать дочерние карты, повторы и пропущенные адреса; это не количество проиндексированных страниц.</p>{{range .Sitemaps}}<article><div><strong><code>{{.URL}}</code></strong><small>Уровень: {{.Depth}} · Попытки: {{.Attempts}}</small><p>Очередь: {{.QueueLabel}} · {{.ResultLabel}}</p>{{if .CheckedAt}}<small>Записей при последнем разборе: {{.Entries}} · {{.CheckedAt.Format "02.01.2006 15:04 MST"}}</small>{{end}}<small>Плановая дата: {{.DueAt.Format "02.01.2006 15:04 MST"}} (не гарантирует срок обхода)</small>{{if .SubmittedAt}}<small>Подано вручную: {{.SubmittedAt.Format "02.01.2006 15:04 MST"}}</small>{{else}}<small>Нет отметки ручной подачи</small>{{end}}{{if and $.Owner $.MapRefreshAllowed (eq .Queue "done")}}<form method="post" action="/workspace/sitemap-refresh"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="property" value="{{$.Property}}"><input type="hidden" name="url" value="{{.URL}}"><button class="secondary">Запросить повторный обход Sitemap</button><small>Общий лимит с переобходом HTML: 5 на сайт за 24 часа, 1 на URL. Срок не гарантируется.</small></form>{{end}}</div></article>{{else}}<p>Сохранённых карт сайта пока нет.</p>{{end}}</div>{{end}}
{{if and .SubmitAllowed .Owner}}<div class="panel"><h2>Добавить страницу, Sitemap или товарный фид</h2><p>Для подтверждённых и допущенных к обходу сайтов. Простые ASCII-адреса без параметров; XML-карты, YML-фиды товаров (.xml, .yml и .gz; до 2 МиБ после распаковки). Товарные фиды обрабатываются краулером; за один проход до 2 000 предложений и 32 новых URL, с действующими лимитами сайта.</p><form method="post" action="/workspace/submit"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><label for="submit_property">Сайт</label><select id="submit_property" name="property" required><option value="">Выберите сайт</option>{{range .Properties}}{{if .Verified}}<option value="{{.ID}}">{{.Origin}}</option>{{end}}{{end}}</select><label for="submit_kind">Тип задания</label><select id="submit_kind" name="kind"><option value="page">HTML-страница</option><option value="sitemap">Sitemap XML / XML.GZ</option><option value="product_feed">Товары — YML / XML / GZ</option></select><label for="submit_url">Полный HTTPS-адрес</label><input id="submit_url" type="url" name="url" maxlength="1024" autocomplete="off" required><small>До 5 новых заданий на сайт за 24 часа. Постановка в очередь не гарантирует индексацию.</small><button>Добавить в очередь</button></form></div>{{end}}
{{if and .ReportAllowed (or .InspectAllowed .AuditAllowed .DuplicateAllowed)}}<div class="panel"><h2>Проверка URL</h2><p>Проверка сохранённого состояния обхода и публикации, без нового сетевого запроса.</p><form method="post" action="/workspace/inspect"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><label for="inspect_property">Подтверждённый сайт</label><select id="inspect_property" name="property" required><option value="">Выберите сайт</option>{{range .Properties}}{{if .Verified}}<option value="{{.ID}}">{{.Origin}}</option>{{end}}{{end}}</select><label for="inspect_url">Полный HTTPS-адрес страницы</label><input id="inspect_url" type="url" name="url" maxlength="1024" autocomplete="off" required><small>Не вводите URL с секретными параметрами.</small>{{if .InspectAllowed}}<button>Проверить URL</button>{{end}}{{if .DuplicateAllowed}}<button class="secondary" formaction="/workspace/duplicates">Найти дубли страницы</button>{{end}}{{if .AuditAllowed}}<button class="secondary" formaction="/workspace/audit">SEO-аудит страницы</button>{{end}}{{if and .Owner .RecrawlAllowed}}<button class="secondary" formaction="/workspace/recrawl">Запросить переобход</button><small>Только для ранее завершённых заданий. До 5 запросов на сайт за 24 часа, не чаще одного на URL за 24 часа. Действует общий лимит; срок обхода не гарантируется.</small>{{end}}</form>{{with .Inspection}}<dl><dt>Адрес</dt><dd><code>{{.URL}}</code></dd><dt>Публикация</dt><dd>{{.StatusLabel}}</dd><dt>Очередь обхода</dt><dd>{{.QueueLabel}}</dd><dt>Попытки в текущем цикле</dt><dd>{{.Attempts}}</dd>{{if .LastChecked}}<dt>Последняя сохранённая проверка</dt><dd>{{.LastChecked.Format "02.01.2006 15:04 MST"}}</dd>{{end}}{{if .DueAt}}<dt>Плановая дата в очереди</dt><dd>{{.DueAt.Format "02.01.2006 15:04 MST"}}</dd>{{end}}</dl><p>Это состояние в базе, а не проверка фактического присутствия в выдаче. Точная причина скрытия не всегда известна.</p>{{end}}</div>{{end}}
{{with .SiteSEO}}<div class="panel"><h2>SEO-аудит сайта</h2><p><strong>{{$.SitemapOrigin}}</strong></p><p>Проверено сохранённых документов: {{.Scanned}}. Допустимых актуальных ревизий: {{.Eligible}}. {{if .Truncated}}Выборка ограничена первыми 2000 документами; отчёт неполный.{{else}}Лимит выборки не превышен.{{end}}</p>{{if .Eligible}}<div class="table-wrap"><table><thead><tr><th>Показатель</th><th>Страниц</th><th>Групп дублей</th></tr></thead><tbody><tr><td>Нет Title</td><td>{{.MissingTitle}}</td><td>—</td></tr><tr><td>Нет Description</td><td>{{.MissingDescription}}</td><td>—</td></tr><tr><td>Нет извлечённого текста заголовков</td><td>{{.MissingHeadings}}</td><td>—</td></tr><tr><td>Одинаковый Title</td><td>{{.TitleDuplicates}}</td><td>{{.TitleGroups}}</td></tr><tr><td>Одинаковый Description</td><td>{{.DescriptionDuplicates}}</td><td>{{.DescriptionGroups}}</td></tr><tr><td>Одинаковый текст (SHA-256)</td><td>{{.BodyDuplicates}}</td><td>{{.BodyGroups}}</td></tr></tbody></table></div><p>Число страниц включает всех участников группы. Категории могут пересекаться. Пустые метатеги не считаются дублями. Для списка совпадений используйте проверку отдельного URL.</p>{{else}}<p>Нет доступных актуальных ревизий для оценки.</p>{{end}}<small>Отчёт основан на сохранённых данных, не проверяет весь живой сайт и не изменяет индексацию. Старые ревизии могут не содержать текста заголовков.</small></div>{{end}}
{{with .Duplicates}}<div class="panel"><h2>Дубли страницы</h2><p><code>{{.URL}}</code></p><p>Сравнение с актуальными допустимыми ревизиями среди первых 2000 сохранённых документов сайта. Не полный аудит живого сайта.</p>{{range .Matches}}<article><div><code>{{.URL}}</code><p>{{if .SameTitle}}Одинаковый Title. {{end}}{{if .SameDescription}}Одинаковый Description. {{end}}{{if .SameBody}}Одинаковый хеш нормализованного текста.{{end}}{{if .NearBody}}Похожий текст (кандидат SimHash, не подтверждённый дубль).{{end}}</p></div></article>{{else}}<p>Совпадений в проверенной выборке не найдено либо нет доступной ревизии.</p>{{end}}{{if .More}}<p>Показаны первые 50 совпадений; есть дополнительные результаты.</p>{{end}}</div>{{end}}
{{with .Audit}}<div class="panel"><h2>SEO-аудит страницы</h2><p><code>{{.URL}}</code></p>{{if .Available}}<p>Сохранённая ревизия от {{.RevisionAt.Format "02.01.2006 15:04 MST"}}. {{if .Published}}Указатель публикации соответствует ревизии.{{else}}Эта ревизия ещё не опубликована.{{end}}</p><dl><dt>Title ({{.TitleChars}} символов)</dt><dd>{{if .Title}}{{.Title}}{{else}}Отсутствует{{end}}</dd><dt>Description ({{.DescriptionChars}} символов)</dt><dd>{{if .Description}}{{.Description}}{{else}}Отсутствует{{end}}</dd><dt>Символов в извлечённом тексте заголовков</dt><dd>{{.HeadingChars}}</dd><dt>Структура H1–H6</dt><dd>{{if .HeadingStructure.Observed}}H1: {{index .HeadingStructure.Counts 0}} · H2: {{index .HeadingStructure.Counts 1}} · H3: {{index .HeadingStructure.Counts 2}} · H4: {{index .HeadingStructure.Counts 3}} · H5: {{index .HeadingStructure.Counts 4}} · H6: {{index .HeadingStructure.Counts 5}}. Пропусков уровней: {{.HeadingStructure.Skips}}.{{else}}Нет данных; требуется обход новым парсером.{{end}}</dd><dt>Размер нормализованного текста</dt><dd>{{.BodyBytes}} байт</dd>{{if .ProfileVersion}}<dt>Предполагаемый тип страницы</dt><dd>{{.Profile.Kind}}</dd><dt>Группа письменности (не определение языка)</dt><dd>{{.Profile.Language}}</dd><dt>Токенов текста</dt><dd>{{.TokenCount}}</dd>{{else}}<dt>Профиль контента</dt><dd>Ожидает нового обхода</dd>{{end}}<dt>Предполагаемая CMS</dt><dd>{{if .CMS}}{{.CMS}} (сила признаков {{.CMSConfidence}}/2){{else}}Не определена{{end}}</dd><dt>Признаки Schema.org (битовая маска)</dt><dd>{{.SchemaTypes}} — 1 Product, 2 Organization, 4 LocalBusiness, 8 Article, 16 Service</dd></dl><h3>Рекомендации</h3>{{range .Suggestions}}<p>{{.}}</p>{{else}}<p>По проверенным параметрам дополнительных рекомендаций нет.</p>{{end}}<small>Рекомендации по длине — ориентиры, не правила ранжирования. Старые ревизии могут не содержать новых сигналов. Это сохранённые данные, не проверка живой страницы.</small>{{else}}<p>Нет доступной актуальной ревизии для аудита.</p>{{end}}</div>{{end}}
{{if .Report}}<div class="panel"><h2>Индексация</h2>{{if not .Report.Coverage.Registered}}<p>Сайт ещё не зарегистрирован в системе обхода.</p>{{else}}{{if not .Report.Coverage.Approved}}<p>Источник не допущен к индексации.</p>{{end}}<div class="stats"><div><small>Известные URL</small><strong>{{.Report.Coverage.Known}}</strong></div><div><small>Опубликовано</small><strong>{{.Report.Coverage.Published}}</strong></div><div><small>В очереди</small><strong>{{.Report.Coverage.Queued}}</strong></div><div><small>Ошибки обхода</small><strong>{{.Report.Coverage.Failed}}</strong></div></div><p>Обрабатывается: {{.Report.Coverage.Leased}} · Приостановлено: {{.Report.Coverage.Paused}} · Завершено: {{.Report.Coverage.Done}} · Документов: {{.Report.Coverage.Documents}} · Скрыто: {{.Report.Coverage.Hidden}}</p>{{if .Report.Coverage.LastChecked}}<p>Последняя проверка: {{.Report.Coverage.LastChecked.Format "02.01.2006 15:04 MST"}}</p>{{end}}<small>Приостановленные задания исключены из активной очереди, но остаются в числе известных URL. Данные реестра публикаций PostgreSQL, не независимая сверка поискового индекса.</small>{{end}}</div>
{{if .SyncAllowed}}<div class="panel"><h2>AIONET Sync</h2><p>Уведомления о новых, изменённых или удалённых URL. Индексация только после независимой проверки краулером. До 20 URL за запрос, 50 URL в сутки на сайт.</p>{{if .SyncToken}}<p>Скопируйте секрет сейчас; повторно он не показывается.</p><pre><code>{{.SyncToken}}</code></pre>{{end}}{{range .SyncKeys}}<p>{{.Protocol}} · {{if .Active}}активен{{else}}неактивен{{end}} · до {{.Expires.Format "02.01.2006 15:04 MST"}}</p>{{else}}<p>Нет ключей.</p>{{end}}<form method="post" action="/workspace/sync-key"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><input type="hidden" name="protocol" value="native"><input type="hidden" name="action" value="issue"><input type="hidden" name="key" value=""><button class="secondary">Создать / заменить секрет</button></form><form method="post" action="/workspace/sync-key"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><input type="hidden" name="protocol" value="native"><input type="hidden" name="action" value="revoke"><input type="hidden" name="key" value=""><button class="secondary">Отозвать секрет</button></form><form method="post" action="/workspace/sync-key"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><input type="hidden" name="protocol" value="indexnow"><input type="hidden" name="action" value="issue"><label>Существующий публичный ключ IndexNow <input name="key" maxlength="128" required></label><button class="secondary">Зарегистрировать / заменить ключ IndexNow</button></form><form method="post" action="/workspace/sync-key"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><input type="hidden" name="protocol" value="indexnow"><input type="hidden" name="action" value="revoke"><input type="hidden" name="key" value=""><button class="secondary">Отозвать ключ IndexNow</button></form><small>API POST /sync/v1/events; локальная совместимость GET/POST /indexnow для заранее подтверждённых сайтов. Ключи действуют не более 30 дней.</small></div>{{end}}{{with .Intelligence}}<div class="panel"><h2>SiteRank</h2>{{with .Rank}}<div class="stats"><div><small>Ссылочная оценка (0–100)</small><strong>{{.Score}}</strong></div><div><small>Достаточность наблюдений (0–100)</small><strong>{{.ConfidenceLabel}}</strong></div><div><small>Независимые группы ссылок</small><strong>{{.Inlinks}}</strong></div></div><p>Расчёт: {{.ObservedAt.Format "02.01.2006 15:04 MST"}}. {{if .Active}}Версия графа соответствует реестру публикаций.{{else}}Снимок устарел; не используется как актуальный сигнал.{{end}}</p>{{else}}<p>Пока нет расчёта. Неизвестный сайт получает нейтральный сигнал.</p>{{end}}<small>Группировка по регистрируемым доменам; оценка не доказывает качество, безопасность или владельца сайта.</small></div><div class="panel"><h2>История индексации</h2><p>Один сохранённый снимок в сутки UTC. Пропущенные дни не заменяются нулями.</p><div class="table-wrap"><table><thead><tr><th>Дата</th><th>Известно URL</th><th>Ожидают / обходятся</th><th>Ошибки</th><th>Документы</th><th>Опубликовано</th></tr></thead><tbody>{{range .Days}}<tr><td>{{.Day}}</td><td>{{.Known}}</td><td>{{.Pending}}</td><td>{{.Failed}}</td><td>{{.Documents}}</td><td>{{.Published}}</td></tr>{{else}}<tr><td colspan="6">История ещё не собрана.</td></tr>{{end}}</tbody></table></div></div>{{end}}<div class="panel"><h2>AIONET Metrics</h2>{{if .CounterSetup}}{{if .Counter}}<p>Идентификатор счётчика: <code>{{.Counter.ID}}</code> ({{if .Counter.Active}}активен{{else}}отключён{{end}})</p>{{if and .Owner .MetricLifecycle}}<form method="post" action="/workspace/metric-state"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><input type="hidden" name="kind" value=""><input type="hidden" name="key" value=""><input type="hidden" name="active" value="{{if .Counter.Active}}false{{else}}true{{end}}"><button class="secondary">{{if .Counter.Active}}Приостановить счётчик{{else}}Возобновить счётчик{{end}}</button><small>История и квоты сохраняются.</small></form>{{end}}{{if .MetricsSnippet}}<h3>Код установки</h3><pre><code>{{.MetricsSnippet}}</code></pre><small>Разместите скрипт на подтверждённом сайте. Если используете CSP, разрешите этот HTTPS-источник в script-src и connect-src. Вызывайте методы только после получения необходимых разрешений посетителя.</small>{{else}}<p>Адрес отдельного HTTPS-коллектора ещё не настроен оператором.</p>{{end}}<p>После загрузки скрипта вызовите <code>OLYMetrics.pageview("home")</code> или <code>OLYMetrics.goal("lead")</code> для зарегистрированной цели.</p><p>Зарегистрированные ключи:</p><ul>{{range .Counter.Keys}}<li><code>{{.Kind}} / {{.Key}}</code>{{if not .Active}} (отключён){{end}}{{if and $.Owner $.MetricLifecycle}}<form method="post" action="/workspace/metric-state"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="property" value="{{$.Property}}"><input type="hidden" name="kind" value="{{.Kind}}"><input type="hidden" name="key" value="{{.Key}}"><input type="hidden" name="active" value="{{if .Active}}false{{else}}true{{end}}"><button class="secondary">{{if .Active}}Отключить{{else}}Включить{{end}}</button></form>{{end}}</li>{{end}}</ul>{{if and .Owner .Counter.Active}}<form method="post" action="/workspace/key"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><label for="kind">Тип события</label><select id="kind" name="kind"><option value="pageview">Просмотр</option><option value="goal">Цель</option></select><label for="key">Ключ (без персональных данных)</label><input id="key" name="key" pattern="[a-z][a-z0-9_-]{0,47}" maxlength="48" required><button>Добавить ключ</button></form>{{end}}{{else}}<p>Счётчик ещё не создан.</p>{{if .Owner}}<form method="post" action="/workspace/counter"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="property" value="{{.Property}}"><button>Создать счётчик</button></form>{{end}}{{end}}{{end}}<nav aria-label="Период отчёта"><a href="/workspace/report?project={{.Project}}&amp;property={{.Property}}&amp;days=7">7 дней</a> · <a href="/workspace/report?project={{.Project}}&amp;property={{.Property}}&amp;days=30">30 дней</a> · <a href="/workspace/report?project={{.Project}}&amp;property={{.Property}}&amp;days=90">90 дней</a></nav><p>Период: {{.Period}} дней, UTC. Сегодняшние данные неполные.</p><div class="stats"><div><small>Просмотры</small><strong>{{.Report.Pageviews}}</strong></div><div><small>Цели</small><strong>{{.Report.Goals}}</strong></div></div>{{if .MetricLifecycle}}<h3>Просмотры и цели по ключам</h3><div class="table-wrap"><table><thead><tr><th>Тип</th><th>Ключ</th><th>Статус</th><th>События</th></tr></thead><tbody>{{range .MetricTotals}}<tr><td>{{.Kind}}</td><td>{{.Key}}</td><td>{{if .Active}}Включён{{else}}Отключён{{end}}</td><td>{{.Events}}</td></tr>{{else}}<tr><td colspan="4">Нет зарегистрированных ключей</td></tr>{{end}}</tbody></table></div>{{end}}<small>Количество зарегистрированных событий, не уникальные посетители. Нулевые значения могут означать отсутствие установленного счётчика.</small><div class="table-wrap"><table><thead><tr><th>Дата</th><th>Просмотры</th><th>Цели</th></tr></thead><tbody>{{range .Report.Days}}<tr><td>{{.Date}}</td><td>{{.Pageviews}}</td><td>{{.Goals}}</td></tr>{{end}}</tbody></table></div></div>{{end}}
{{if and .Owner .BillingAllowed}}<div class="panel"><h2>Тарифы и оплата</h2><p>Предоплата на 30 дней без автосписаний. Квота считается по календарному месяцу UTC, оплата не обнуляет использованные запросы. Новый период доступен после окончания действующего.</p>{{range .Billing.Offers}}<article><div><strong>{{.Product}}</strong><small>{{.Limit}} запросов/месяц · {{.Price}} за 30 дней</small></div><form method="post" action="/workspace/billing-order"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="product" value="{{.Product}}"><input type="hidden" name="limit" value="{{.Limit}}"><input type="hidden" name="amount" value="{{.Amount}}"><button>Создать заказ</button></form></article>{{else}}<p>Платные тарифы пока не опубликованы.</p>{{end}}<h3>История заказов</h3>{{range .Billing.Orders}}<article><div><strong>{{.Product}} — {{.Price}}</strong><small>{{.StatusLabel}} · {{.Created.Format "02.01.2006 15:04 MST"}}</small>{{if .Until}}<small>Период до {{.Until.Format "02.01.2006"}}</small>{{end}}{{if .Refunded}}<small>Возвращено (коп.): {{.Refunded}}</small>{{end}}<small>Заказ: {{.ID}}</small></div>{{if .URL}}<a href="{{.URL}}" rel="noreferrer noopener">Перейти к оплате</a>{{end}}</article>{{else}}<p>Заказов нет.</p>{{end}}<p><a href="/workspace?project={{.Project}}">Обновить статус оплаты</a>. Ссылка появляется после обработки заказа. Возврат на сайт не означает успешную оплату.</p></div>{{end}}
{{if and .Owner .APISetup}}<div class="panel"><h2>AIONET API</h2><p>Ключи для серверной интеграции. Не размещайте секрет в браузере или публичном коде.</p>{{range .API.Plans}}<article><div><strong>{{.Product}}</strong><small>{{if .Active}}Активен{{else}}Недоступен{{end}} · Использовано: {{.Used}} / {{.Limit}} за месяц UTC</small><small>До {{.Until.Format "02.01.2006"}}</small></div></article>{{else}}<p>Нет подключённых тарифов API.</p>{{end}}
{{range .API.Plans}}{{if .Active}}{{if eq .Product "business_search"}}<form method="post" action="/workspace/api-issue"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="product" value="business_search"><input type="hidden" name="property" value=""><button>Создать ключ Business Search</button></form>{{else if eq .Product "site_search"}}<form method="post" action="/workspace/api-issue"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="product" value="site_search"><label for="api_property">Подтверждённый сайт</label><select id="api_property" name="property" required><option value="">Выберите сайт</option>{{range $.Properties}}{{if .Verified}}<option value="{{.ID}}">{{.Origin}}</option>{{end}}{{end}}</select><button>Создать ключ Site Search</button></form>{{end}}{{end}}{{end}}
{{if .APIToken}}<div class="notice"><strong>Секрет нового ключа (показывается один раз)</strong><p><code>{{.APIToken}}</code></p><p>Сохраните его в защищённом серверном хранилище.</p></div>{{end}}
{{range .API.Keys}}<article><div><code>{{.ID}}</code><small>{{.Product}} {{.Origin}}</small><small>{{if .Active}}Доступен{{else}}Неактивен{{end}} · до {{.ExpiresAt.Format "02.01.2006"}}</small></div><form method="post" action="/workspace/api-revoke"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="id" value="{{.ID}}"><button class="secondary">Отозвать ключ</button></form></article>{{end}}</div>{{end}}
{{if .Transfer}}{{if .Transfer.CanAccept}}<div class="panel"><h2>Передача владения проектом</h2><p>После принятия вы станете владельцем проекта с доступом к настройкам и биллингу. Прежний владелец станет наблюдателем. Ключи API и оплаченные тарифы принадлежат проекту; их нужно проверить после передачи.</p><form method="post" action="/workspace/team-action"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="action" value="accept-transfer"><input type="hidden" name="target" value=""><label><input type="checkbox" name="confirm" value="yes" required> Подтверждаю действие</label><button class="secondary">Принять владение</button></form></div>{{end}}{{end}}{{if and .Owner .TeamSetup}}<div class="panel"><h2>Команда проекта</h2>{{range .Members}}<article><div><strong>{{.Email}}</strong><small>{{.Role}}</small></div>{{if ne .Role "owner"}}<form method="post" action="/workspace/member"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="member" value="{{.ID}}"><label>Изменить права<select name="role"><option value="seo">SEO</option><option value="analyst">Аналитик</option><option value="developer">Разработчик</option><option value="finance">Финансы</option><option value="viewer">Наблюдатель</option><option value="revoke">Отозвать доступ</option></select></label><button class="secondary">Применить</button></form>{{if $.TeamLifecycle}}<form method="post" action="/workspace/team-action"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="action" value="offer-transfer"><input type="hidden" name="target" value="{{.ID}}"><label><input type="checkbox" name="confirm" value="yes" required> Подтверждаю действие</label><button class="secondary">Предложить передачу владения</button></form>{{end}}{{end}}</article>{{end}}
<form method="post" action="/workspace/invite"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><label for="invite_email">Email сотрудника</label><input id="invite_email" name="email" type="email" maxlength="254" required><label for="invite_role">Роль</label><select id="invite_role" name="role"><option value="seo">SEO</option><option value="analyst">Аналитик</option><option value="developer">Разработчик</option><option value="finance">Финансы</option><option value="viewer">Наблюдатель</option></select><button>Создать приглашение</button></form>
{{if .TeamLifecycle}}<h3>Ожидающие приглашения</h3>{{range .PendingInvites}}<p>{{.Email}} · {{.Role}} · до {{.Expires.Format "02.01.2006 15:04 MST"}}</p><form method="post" action="/workspace/team-action"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="action" value="cancel-invite"><input type="hidden" name="target" value="{{.Email}}"><label><input type="checkbox" name="confirm" value="yes" required> Подтверждаю действие</label><button class="secondary">Отменить приглашение</button></form>{{else}}<p>Нет ожидающих приглашений.</p>{{end}}{{with .Transfer}}<p>Передача предложена участнику {{.Member}} до {{.Expires.Format "02.01.2006 15:04 MST"}}.</p><form method="post" action="/workspace/team-action"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="project" value="{{$.Project}}"><input type="hidden" name="action" value="cancel-transfer"><input type="hidden" name="target" value=""><label><input type="checkbox" name="confirm" value="yes" required> Подтверждаю действие</label><button class="secondary">Отменить передачу</button></form>{{end}}<h3>История изменений доступа</h3>{{range .TeamEvents}}<p>{{.At.Format "02.01.2006 15:04 MST"}} · {{.Action}} · {{.Actor}}{{if .Subject}} → {{.Subject}}{{end}}{{if .Role}} · {{.Role}}{{end}}</p>{{else}}<p>Нет записей.</p>{{end}}{{end}}{{if .Invitation}}<div class="notice"><strong>Одноразовый токен</strong><p><code>{{.Invitation}}</code></p><p>Передайте токен сотруднику по закрытому каналу. Он должен войти с указанной почтой и вставить токен в поле приглашения. Срок — 24 часа. Повторно токен не показывается.</p></div>{{end}}</div>{{end}}
{{if .Owner}}<div class="panel"><h2>Добавить или подтвердить сайт</h2><p>Подтверждение владения через DNS TXT. Права действуют только для указанного HTTPS-сайта.</p><form method="post" action="/workspace/issue"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><label for="origin">HTTPS-адрес</label><input id="origin" type="url" name="origin" placeholder="https://example.org" maxlength="512" required><button>Получить DNS-токен</button></form></div>{{end}}
{{else}}<div class="panel"><p>Выберите проект или создайте новый, чтобы управлять сайтами.</p></div>{{end}}
{{if .Issued}}<div class="panel"><h2>Подтверждение владения</h2><p>Добавьте TXT-запись в DNS:</p><dl><dt>Имя</dt><dd><code>{{.TXTName}}</code></dd><dt>Значение</dt><dd><code>{{.Issued.Token}}</code></dd></dl><p>Токен действителен 24 часа. Сохраните его до проверки.</p><form method="post" action="/workspace/verify"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><input type="hidden" name="challenge" value="{{.Issued.ChallengeID}}"><button>Проверить DNS</button></form></div>{{end}}
{{if and .Owner .Project}}<div class="panel"><h2>Проверить ранее выданный токен</h2><form method="post" action="/workspace/verify"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="project" value="{{.Project}}"><label for="challenge">Идентификатор проверки</label><input id="challenge" name="challenge" maxlength="36" required><button>Проверить</button></form>{{if .Issued}}<p>Идентификатор: <code>{{.Issued.ChallengeID}}</code></p>{{end}}</div>{{end}}
</section></main></body></html>`))
const style=`*{box-sizing:border-box}body{margin:0;color:#172131;background:#f6f7fa;font:15px/1.55 system-ui,sans-serif}header{background:#fff;border-bottom:1px solid #e3e7ed;padding:18px 32px;display:flex;justify-content:space-between;align-items:center;gap:12px}.brand{font-size:29px;font-weight:800;letter-spacing:-.06em;text-decoration:none;color:#172131}.brand span{font-size:15px;letter-spacing:0;font-weight:500;color:#526174}main{max-width:1180px;margin:32px auto;padding:0 24px;display:grid;grid-template-columns:260px minmax(0,1fr);gap:28px}aside,.panel{background:white;border:1px solid #e1e6ed;border-radius:12px;padding:24px}aside{align-self:start}h1{font-size:29px;margin:0 0 20px;letter-spacing:-.035em}h2{font-size:18px;margin:0 0 16px}.panel{margin-bottom:20px}.project{display:block;color:#214f9c;text-decoration:none;padding:10px 0;border-bottom:1px solid #eef0f4;overflow-wrap:anywhere}small{display:block;color:#637083}form{display:flex;flex-direction:column;gap:10px;margin:16px 0 0}header form{margin:0}input,button,select{font:inherit;border-radius:7px;padding:10px 12px;border:1px solid #c8d1df;min-width:0}button{background:#255dc0;color:white;border:1px solid #255dc0;font-weight:600;cursor:pointer}.secondary{background:white;color:#24374f;border-color:#ccd5e0}article{display:flex;gap:10px;flex-wrap:wrap;justify-content:space-between;padding:15px 0;border-bottom:1px solid #edf0f5;overflow-wrap:anywhere}article strong{min-width:0}.verified{color:#176442}.muted{color:#617086}.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(120px,1fr));gap:12px;margin:18px 0}.stats div{padding:14px;border:1px solid #e4e9ef;border-radius:8px}.stats strong{font-size:26px;font-variant-numeric:tabular-nums}.table-wrap{overflow:auto;margin-top:16px;max-height:440px}table{width:100%;border-collapse:collapse;font-variant-numeric:tabular-nums}th,td{text-align:left;padding:9px;border-bottom:1px solid #e9edf2}th{position:sticky;top:0;background:#f6f7fa}nav a{color:#214f9c}.notice{padding:12px;background:#fff;border:1px solid #ccd5e0;border-radius:8px}code{overflow-wrap:anywhere}dt{font-weight:600}dd{margin:0 0 12px}a:focus-visible,button:focus-visible,input:focus-visible{outline:3px solid #7298ec;outline-offset:3px}@media(max-width:720px){main{grid-template-columns:1fr;margin:18px auto;padding:0 12px;gap:16px}header{padding:12px}aside,.panel{padding:18px}h1{font-size:25px}}`

func cookie(r *http.Request,name string)(string,bool){
 value:="";count:=0
 for _,c:=range r.Cookies(){if c.Name==name{value=c.Value;count++}}
 if count!=1{return "",false}
 _,e:=identity.SessionDigest(value);return value,e==nil
}
func csrf(w http.ResponseWriter,r *http.Request)(string,error){
 if t,ok:=cookie(r,csrfName);ok{return t,nil}
 t,_,e:=identity.NewSession();if e!=nil{return "",e}
 http.SetCookie(w,&http.Cookie{Name:csrfName,Value:t,Path:"/",Secure:true,HttpOnly:true,SameSite:http.SameSiteStrictMode,MaxAge:3600})
 return t,nil
}
func fields(r *http.Request,keys ...string)bool{
 if len(r.PostForm)!=len(keys){return false}
 for _,k:=range keys{if len(r.PostForm[k])!=1{return false}}
 return true
}
func(h *Handler) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","no-referrer")
 if r.Method==http.MethodGet&&r.URL.Path=="/workspace/style.css"&&r.URL.RawQuery==""{w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write([]byte(style));return}
 if r.Method!=http.MethodGet&&r.Method!=http.MethodPost{w.WriteHeader(405);return}
 session,ok:=cookie(r,sessionName)
 if !ok{if r.Method==http.MethodGet{http.Redirect(w,r,"/",303)}else{w.WriteHeader(401)};return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
 ctx,cancel:=context.WithTimeout(r.Context(),12*time.Second);defer cancel()
 var p view
 if r.Method==http.MethodGet{
  if (r.URL.Path!="/workspace"&&r.URL.Path!="/workspace/report"&&r.URL.Path!="/workspace/sitemaps"&&r.URL.Path!="/workspace/site-seo")||len(r.URL.RawQuery)>256{w.WriteHeader(404);return}
  q,e:=url.ParseQuery(r.URL.RawQuery)
  if e!=nil{w.WriteHeader(400);return}
  if r.URL.Path=="/workspace/site-seo"{
   if len(q)!=2||len(q["project"])!=1||len(q["property"])!=1||!idPattern.MatchString(q.Get("project"))||!idPattern.MatchString(q.Get("property")){w.WriteHeader(400);return}
   p.Property=q.Get("property");p.SiteSEOPage=true
  }else if r.URL.Path=="/workspace/sitemaps"{
   if len(q)!=2||len(q["project"])!=1||len(q["property"])!=1||!idPattern.MatchString(q.Get("project"))||!idPattern.MatchString(q.Get("property")){w.WriteHeader(400);return}
   p.Property=q.Get("property");p.SitemapPage=true
  }else if r.URL.Path=="/workspace/report"{
   p.Period,e=strconv.Atoi(q.Get("days"))
   if e!=nil||len(q)!=3||len(q["project"])!=1||len(q["property"])!=1||len(q["days"])!=1||!idPattern.MatchString(q.Get("project"))||!idPattern.MatchString(q.Get("property"))||(p.Period!=7&&p.Period!=30&&p.Period!=90){w.WriteHeader(400);return}
   p.Property=q.Get("property")
  }else if len(q)>1||len(q)>0&&(len(q["project"])!=1||!idPattern.MatchString(q.Get("project"))){w.WriteHeader(400);return}
  p.Project=q.Get("project");p.CSRF,e=csrf(w,r);if e!=nil{w.WriteHeader(503);return}
 }else{
  if r.URL.RawQuery!=""||r.URL.ForceQuery||len(r.Header.Values("Origin"))!=1||r.Header.Get("Origin")!=h.origin{w.WriteHeader(403);return}
  media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if len(r.Header.Values("Content-Type"))!=1||e!=nil||media!="application/x-www-form-urlencoded"||len(r.Header.Values("Content-Encoding"))!=0{w.WriteHeader(415);return}
  r.Body=http.MaxBytesReader(w,r.Body,2048)
  if e=r.ParseForm();e!=nil{w.WriteHeader(400);return}
  token,valid:=cookie(r,csrfName);if !valid||len(r.PostForm["csrf"])!=1||subtle.ConstantTimeCompare([]byte(token),[]byte(r.PostForm.Get("csrf")))!=1{w.WriteHeader(403);return}
  p.CSRF=token
  p.Project=r.PostForm.Get("project")
  if p.Project!=""&&!idPattern.MatchString(p.Project){w.WriteHeader(400);return}
 }
 projects,e:=h.store.Projects(ctx,session);if e!=nil{w.WriteHeader(403);return};p.Projects=projects
 mapRefresh,hasMapRefresh:=h.store.(SitemapRefresher);p.MapRefreshAllowed=hasMapRefresh
 sitemapReporter,hasSitemaps:=h.store.(SitemapReporter);p.SitemapAllowed=hasSitemaps
 submitter,hasSubmit:=h.store.(URLSubmitter);p.SubmitAllowed=hasSubmit
 recrawl,hasRecrawl:=h.store.(RecrawlRequester);p.RecrawlAllowed=hasRecrawl
 siteSEO,hasSiteSEO:=h.store.(SiteSEOReporter);p.SiteSEOAllowed=hasSiteSEO
 duplicates,hasDuplicates:=h.store.(DuplicateFinder);p.DuplicateAllowed=hasDuplicates
 auditor,hasAudit:=h.store.(SEOAuditor);p.AuditAllowed=hasAudit
 inspector,hasInspector:=h.store.(URLInspector);p.InspectAllowed=hasInspector
 regions,hasRegions:=h.store.(RegionBackend);p.Regions=search.Regions()
 reset,hasReset:=h.store.(PropertyReset);p.PropertyReset=hasReset
 team,hasTeam:=h.store.(TeamSetup);p.TeamSetup=hasTeam
 lifecycleTeam,hasLifecycleTeam:=h.store.(TeamLifecycle);p.TeamLifecycle=hasLifecycleTeam
 api,hasAPI:=h.store.(APISetup);p.APISetup=hasAPI
 syncManager,hasSync:=h.store.(SyncManager);hasSync=hasSync&&h.syncEnabled
 billing,hasBilling:=h.store.(BillingBackend)
 review,hasReview:=h.store.(SourceReviewBackend)
 backlinks,hasBacklinks:=h.store.(BacklinkBackend)
 if p.Project!=""{
  found:=false
  for _,x:=range projects{if x.ID==p.Project{found=true;p.Owner=x.Role=="owner";p.ReportAllowed=x.Role=="owner"||x.Role=="seo"||x.Role=="analyst";break}}
  if !found{w.WriteHeader(403);return}
 }
 if r.Method==http.MethodPost{
  switch r.URL.Path{
  case "/workspace/create":
   if !fields(r,"csrf","name"){w.WriteHeader(400);return}
   id,e:=h.store.CreateProject(ctx,session,r.PostForm.Get("name"));if e!=nil||!idPattern.MatchString(id){w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+id,303);return
  case "/workspace/issue":
   if !p.Owner||!fields(r,"csrf","project","origin"){w.WriteHeader(403);return}
   issued,e:=h.store.Issue(ctx,session,p.Project,r.PostForm.Get("origin"),webmaster.DNS)
   if e!=nil{p.Message="Не удалось выдать токен. Проверьте адрес и лимит выдачи."}else{
    u,e:=url.Parse(issued.Origin);if e!=nil{w.WriteHeader(503);return}
    p.Issued=&issued;p.TXTName="_oly-verify."+u.Hostname()
   }
  case "/workspace/billing-order":
   if !hasBilling||!p.Owner||!fields(r,"csrf","project","product","limit","amount"){w.WriteHeader(403);return}
   limit,e:=strconv.Atoi(r.PostForm.Get("limit"));if e!=nil{w.WriteHeader(400);return}
   amount,e:=strconv.Atoi(r.PostForm.Get("amount"));if e!=nil{w.WriteHeader(400);return}
   if _,e=billing.CreateBillingOrder(ctx,session,p.Project,r.PostForm.Get("product"),limit,amount);e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/api-issue":
   if !hasAPI||!p.Owner||!fields(r,"csrf","project","product","property"){w.WriteHeader(403);return}
   token,e:=api.IssueAPIKey(ctx,session,p.Project,r.PostForm.Get("product"),r.PostForm.Get("property"))
   if e!=nil{w.WriteHeader(409);return};p.APIToken=token
  case "/workspace/api-revoke":
   if !hasAPI||!p.Owner||!fields(r,"csrf","project","id"){w.WriteHeader(403);return}
   if e:=api.RevokeAPIKey(ctx,session,p.Project,r.PostForm.Get("id"));e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/invite":
   if !hasTeam||!p.Owner||!fields(r,"csrf","project","email","role"){w.WriteHeader(403);return}
   token,e:=team.Invite(ctx,session,p.Project,r.PostForm.Get("email"),r.PostForm.Get("role"))
   if e!=nil{w.WriteHeader(409);return}
   p.Invitation=token
  case "/workspace/join":
   if !hasTeam||!fields(r,"csrf","token"){w.WriteHeader(400);return}
   id,e:=team.AcceptInvite(ctx,session,r.PostForm.Get("token"));if e!=nil||!idPattern.MatchString(id){w.WriteHeader(403);return}
   http.Redirect(w,r,"/workspace?project="+id,303);return
  case "/workspace/team-action":
   action:=r.PostForm.Get("action");if !hasLifecycleTeam||p.Project==""||!fields(r,"csrf","project","action","target","confirm")||r.PostForm.Get("confirm")!="yes"||action!="accept-transfer"&&!p.Owner{w.WriteHeader(403);return}
   if e:=lifecycleTeam.TeamAction(ctx,session,p.Project,action,r.PostForm.Get("target"));e!=nil{w.WriteHeader(409);return};http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/member":
   if !hasTeam||!p.Owner||!fields(r,"csrf","project","member","role")||!idPattern.MatchString(r.PostForm.Get("member")){w.WriteHeader(403);return}
   if e:=team.ChangeMember(ctx,session,p.Project,r.PostForm.Get("member"),r.PostForm.Get("role"));e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/counter","/workspace/key","/workspace/metric-state":
   setup,ok:=h.store.(CounterSetup);if !ok{w.WriteHeader(503);return}
   property:=r.PostForm.Get("property")
   if !p.Owner||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   eligible:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{eligible=true;break}}
   if !eligible{w.WriteHeader(403);return}
   if r.URL.Path=="/workspace/counter"{
    if !fields(r,"csrf","project","property"){w.WriteHeader(400);return}
    _,e=setup.CreateCounter(ctx,session,p.Project,property)
   }else if r.URL.Path=="/workspace/metric-state"{
    lifecycle,ok:=h.store.(MetricLifecycle);if !ok{w.WriteHeader(503);return}
    active:=r.PostForm.Get("active")
    if !fields(r,"csrf","project","property","kind","key","active")||(active!="true"&&active!="false"){w.WriteHeader(400);return}
    e=lifecycle.SetMetricState(ctx,session,p.Project,property,r.PostForm.Get("kind"),r.PostForm.Get("key"),active=="true")
   }else{
    if !fields(r,"csrf","project","property","kind","key"){w.WriteHeader(400);return}
    e=setup.RegisterMetricKey(ctx,session,p.Project,property,r.PostForm.Get("kind"),r.PostForm.Get("key"))
   }
   if e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace/report?project="+p.Project+"&property="+property+"&days=30",303);return
  case "/workspace/sitemap-refresh":
   property:=r.PostForm.Get("property")
   if !hasMapRefresh||!hasSitemaps||!p.Owner||!fields(r,"csrf","project","property","url")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   status,e:=mapRefresh.RequestSitemapRefresh(ctx,session,p.Project,property,r.PostForm.Get("url"))
   if e!=nil{p.Message="Не удалось запросить повторный обход карты."}else{
    switch status{
    case "scheduled":p.Message="Запрос на повторный обход Sitemap принят."
    case "already_due":p.Message="Карта уже ожидает планового переобхода."
    case "not_eligible":p.Message="Требуется ранее завершённое разрешённое XML-задание."
    case "cooldown":p.Message="Повторный запрос доступен не ранее чем через 24 часа."
    case "quota":p.Message="Общий лимит переобхода исчерпан."
    default:w.WriteHeader(503);return
    }
   }
   p.Property=property;p.SitemapPage=true
  case "/workspace/sync-key":
   property,protocol,action:=r.PostForm.Get("property"),r.PostForm.Get("protocol"),r.PostForm.Get("action")
   if !hasSync||!p.Owner||!fields(r,"csrf","project","property","protocol","action","key")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   token,e:=syncManager.ManageSync(ctx,session,p.Project,property,protocol,action,r.PostForm.Get("key"));if e!=nil{w.WriteHeader(409);return};p.SyncToken=token;p.Property=property;p.Period=30;p.Message="Настройки AIONET Sync сохранены."
  case "/workspace/submit":
   property,kind:=r.PostForm.Get("property"),r.PostForm.Get("kind")
   if !hasSubmit||!p.Owner||!fields(r,"csrf","project","property","url","kind")||!idPattern.MatchString(property)||kind!="page"&&kind!="sitemap"&&kind!="product_feed"{w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   status,e:=submitter.SubmitURL(ctx,session,p.Project,property,r.PostForm.Get("url"),kind)
   if e!=nil{p.Message="Не удалось добавить адрес. Проверьте формат и права доступа."}else{
    switch status{
    case "queued":p.Message="Задание добавлено в очередь. Индексация зависит от результатов обхода и правил публикации."
    case "already_known":p.Message="Адрес уже известен системе."
    case "not_eligible":p.Message="Адрес не соответствует правилам допуска."
    case "quota":p.Message="Лимит новых заявок исчерпан."
    case "capacity":p.Message="Очередь достигла лимита ёмкости."
    default:w.WriteHeader(503);return
    }
   }
  case "/workspace/recrawl":
   property:=r.PostForm.Get("property")
   if !hasRecrawl||!p.Owner||!fields(r,"csrf","project","property","url")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   status,e:=recrawl.RequestRecrawl(ctx,session,p.Project,property,r.PostForm.Get("url"))
   if e!=nil{p.Message="Не удалось запросить переобход. Проверьте адрес и права доступа."}else{
    switch status{
    case "scheduled":p.Message="Запрос на переобход принят. Страница будет обработана в порядке обычной очереди при соблюдении правил обхода."
    case "already_due":p.Message="Страница уже ожидает планового переобхода."
    case "not_eligible":p.Message="Запрос недоступен: требуется ранее завершённое и разрешённое HTML-задание."
    case "cooldown":p.Message="Повторный запрос для этого URL доступен не ранее чем через 24 часа после предыдущего."
    case "quota":p.Message="Лимит запросов на переобход исчерпан."
    default:w.WriteHeader(503);return
    }
   }
  case "/workspace/duplicates":
   property:=r.PostForm.Get("property")
   if !hasDuplicates||!p.ReportAllowed||!fields(r,"csrf","project","property","url")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   result,e:=duplicates.Duplicates(ctx,session,p.Project,property,r.PostForm.Get("url"))
   if e!=nil{p.Message="Не удалось проверить дубли. Проверьте адрес и права доступа."}else{p.Duplicates=&result}
  case "/workspace/audit":
   property:=r.PostForm.Get("property")
   if !hasAudit||!p.ReportAllowed||!fields(r,"csrf","project","property","url")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   audit,e:=auditor.AuditURL(ctx,session,p.Project,property,r.PostForm.Get("url"))
   if e!=nil{p.Message="Не удалось получить SEO-аудит. Проверьте адрес и права доступа."}else{p.Audit=&audit}
  case "/workspace/inspect":
   property:=r.PostForm.Get("property")
   if !hasInspector||!p.ReportAllowed||!fields(r,"csrf","project","property","url")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   result,e:=inspector.InspectURL(ctx,session,p.Project,property,r.PostForm.Get("url"))
   if e!=nil{p.Message="Не удалось проверить URL. Убедитесь, что адрес относится к выбранному подтверждённому сайту."}else{p.Inspection=&result}
  case "/workspace/source-review":
   property:=r.PostForm.Get("property")
   if !hasReview||!p.Owner||!fields(r,"csrf","project","property")||!idPattern.MatchString(property){w.WriteHeader(403);return}
   props,e:=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}
   verified:=false;for _,prop:=range props{if prop.ID==property&&prop.Verified{verified=true;break}}
   if !verified{w.WriteHeader(403);return}
   status,e:=review.RequestSourceReview(ctx,session,p.Project,property)
   if e!=nil{w.WriteHeader(409);return}
   switch status{
   case "queued":p.Message="Сайт отправлен на модерацию."
   case "pending":p.Message="Заявка уже ожидает рассмотрения."
   case "already_approved":p.Message="Источник уже допущен к обходу."
   case "cooldown":p.Message="Повторная заявка доступна через 24 часа."
   case "capacity":p.Message="Лимит заявок исчерпан."
   default:w.WriteHeader(503);return
   }
  case "/workspace/region":
   property,region:=r.PostForm.Get("property"),r.PostForm.Get("region")
   if !hasRegions||!p.Owner||!fields(r,"csrf","project","property","region")||!idPattern.MatchString(property)||!search.ValidRegion(region){w.WriteHeader(403);return}
   if e:=regions.SetPropertyRegion(ctx,session,p.Project,property,region);e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/reset-verification":
   property:=r.PostForm.Get("property")
   if !hasReset||!p.Owner||!fields(r,"csrf","project","property","confirm")||!idPattern.MatchString(property)||r.PostForm.Get("confirm")!="yes"{w.WriteHeader(403);return}
   if e:=reset.ResetVerification(ctx,session,p.Project,property);e!=nil{w.WriteHeader(409);return}
   http.Redirect(w,r,"/workspace?project="+p.Project,303);return
  case "/workspace/verify":
   if !p.Owner||!fields(r,"csrf","project","challenge")||!idPattern.MatchString(r.PostForm.Get("challenge")){w.WriteHeader(403);return}
   _,e:=h.store.Verify(ctx,session,p.Project,r.PostForm.Get("challenge"),h.dns,nil)
   if e!=nil{p.Message="Подтверждение не получено. Проверьте TXT-запись и срок токена."}else{p.Message="Владение сайтом подтверждено."}
  default:w.WriteHeader(404);return
  }
 }
 if p.Project!=""{p.Properties,e=h.store.Properties(ctx,session,p.Project);if e!=nil{w.WriteHeader(403);return}}
 if hasRegions&&p.Owner&&p.Project!=""{if values,err:=regions.PropertyRegions(ctx,session,p.Project);err==nil{p.RegionAllowed=true;p.PropertyRegions=values}}
 if hasReview&&p.ReportAllowed&&p.Project!=""{p.SourceReviews,e=review.PropertyReviews(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return};p.ReviewAllowed=true}
 if hasBilling&&p.Owner&&p.Project!=""{p.Billing,e=billing.Billing(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return};p.BillingAllowed=true}
 if hasAPI&&p.Owner&&p.Project!=""{p.API,e=api.APISettings(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return}}
 if hasTeam&&p.Owner&&p.Project!=""{p.Members,e=team.Team(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return}}
 if hasLifecycleTeam&&p.Project!=""{p.Transfer,e=lifecycleTeam.TransferStatus(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return};if p.Owner{p.PendingInvites,p.TeamEvents,e=lifecycleTeam.TeamLifecycle(ctx,session,p.Project);if e!=nil{w.WriteHeader(503);return}}}
 if p.Property!=""{
  if !p.ReportAllowed{w.WriteHeader(403);return}
  verified:=false
  for _,prop:=range p.Properties{if prop.ID==p.Property&&prop.Verified{verified=true;p.SitemapOrigin=prop.Origin;break}}
  if !verified{w.WriteHeader(403);return}
  if p.SiteSEOPage{
   if !hasSiteSEO{w.WriteHeader(503);return}
   result,e:=siteSEO.SiteAudit(ctx,session,p.Project,p.Property)
   if e!=nil||!result.Valid(){w.WriteHeader(503);return}
   p.SiteSEO=&result
   if hasBacklinks{p.Backlinks,e=backlinks.Backlinks(ctx,session,p.Project,p.Property);if e!=nil{w.WriteHeader(503);return};p.BacklinksAllowed=true}
  }else if p.SitemapPage{
   if !hasSitemaps{w.WriteHeader(503);return}
   p.Sitemaps,e=sitemapReporter.Sitemaps(ctx,session,p.Project,p.Property)
   if e!=nil{w.WriteHeader(503);return}
   for _,m:=range p.Sitemaps{if !strings.HasPrefix(m.URL,p.SitemapOrigin+"/"){w.WriteHeader(503);return}}
  }else{
  reporter,ok:=h.store.(Reporter);if !ok{w.WriteHeader(503);return}
  report,e:=reporter.Report(ctx,session,p.Project,p.Property,p.Period)
  if e!=nil{w.WriteHeader(503);return}
  p.Report=&report
  if hasSync&&p.Owner{p.SyncAllowed=true;p.SyncKeys,e=syncManager.SyncStatus(ctx,session,p.Project,p.Property);if e!=nil{w.WriteHeader(503);return}}
  if intelligence,ok:=h.store.(IntelligenceReporter);ok{
   v,e:=intelligence.SiteIntelligence(ctx,session,p.Project,p.Property,p.Period);if e!=nil{w.WriteHeader(503);return};p.Intelligence=&v
  }
  if setup,ok:=h.store.(CounterSetup);ok{
   p.CounterSetup=true;p.Counter,e=setup.CounterConfig(ctx,session,p.Project,p.Property)
   if e!=nil{w.WriteHeader(503);return}
   if p.Counter!=nil && h.metricsOrigin!=""{
    p.MetricsOrigin=h.metricsOrigin
    p.MetricsSnippet=metricsSnippet(h.metricsOrigin,p.Counter.ID)
   }
  }
  if lifecycle,ok:=h.store.(MetricLifecycle);ok{
   p.MetricLifecycle=true;p.MetricTotals,e=lifecycle.MetricKeyReport(ctx,session,p.Project,p.Property,p.Period)
   if e!=nil{w.WriteHeader(503);return}
  }
  }
 }
 var b bytes.Buffer
 if e=layout.Execute(&b,p);e!=nil{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
