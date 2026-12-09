package sourceadmin

import(
 "bytes"
 "encoding/json"
 "errors"
 "html/template"
 "io"
 "net/http"
 "os"
 "strconv"
 "syscall"
 "time"
)

type OpsUnit struct{
 Name,Active,Loaded string
 MemoryBytes *uint64 `json:"memory_bytes"`
 MemoryLimit *uint64 `json:"memory_limit"`
 Tasks *uint64 `json:"tasks"`
 CPUCores *float64 `json:"cpu_cores"`
 IOPressure *float64 `json:"io_pressure"`
 OOMKills *uint64 `json:"oom_kills"`
}
type OpsDisk struct{Path string;Total uint64 `json:"total_bytes"`;Available uint64 `json:"available_bytes"`;ReserveOK bool `json:"reserve_ok"`}
type OpsCorpus struct{Published,Documents,Jobs,Outbox uint64;Postgres uint64 `json:"postgres_bytes"`}
type OpsScenario struct{
 Monthly uint64 `json:"monthly_rub"`
 Target uint64 `json:"target_documents"`
 Budget uint64 `json:"disk_budget_bytes"`
 BytesPer *float64 `json:"bytes_per_document"`
 Projected *json.Number `json:"projected_bytes"`
 Ceiling *json.Number `json:"disk_document_ceiling"`
 Cost *float64 `json:"monthly_rub_per_1000_published"`
}
type OpsSnapshot struct{
 Schema int
 ObservedAt time.Time `json:"observed_at"`
 Release string
 Units []OpsUnit
 Disks []OpsDisk
 Corpus *OpsCorpus
 Scenario OpsScenario
 Stale bool `json:"-"`
}
func LoadOps(path string,now time.Time)(OpsSnapshot,error){
 var s OpsSnapshot
 info,e:=os.Lstat(path);if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0022!=0{return s,errors.New("snapshot unavailable")}
 st,ok:=info.Sys().(*syscall.Stat_t);if !ok||st.Uid!=0||st.Nlink!=1{return s,errors.New("untrusted snapshot")}
 f,e:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0);if e!=nil{return s,e};defer f.Close()
 after,e:=f.Stat();if e!=nil||!os.SameFile(info,after){return s,errors.New("snapshot changed")}
 raw,e:=io.ReadAll(io.LimitReader(f,(256<<10)+1))
 if e!=nil||len(raw)>256<<10||json.Unmarshal(raw,&s)!=nil||s.Schema!=1||s.ObservedAt.IsZero()||s.ObservedAt.After(now)||len(s.Units)>16||len(s.Disks)<1||len(s.Disks)>4||s.Release==""||len(s.Release)>64{return OpsSnapshot{},errors.New("invalid snapshot")}
 for _,d:=range s.Disks{if d.Total==0||d.Available>d.Total||len(d.Path)>256{return OpsSnapshot{},errors.New("invalid disk")}}
 if s.Corpus!=nil&&s.Corpus.Published>s.Corpus.Documents{return OpsSnapshot{},errors.New("invalid corpus")}
 s.Stale=now.Sub(s.ObservedAt)>5*time.Minute
 return s,nil
}
var opsLayout=template.Must(template.New("ops").Funcs(template.FuncMap{
 "integer":func(v *json.Number)string{if v==nil{return "нет данных"};return v.String()},
 "gib":func(v uint64)string{return formatMetric(float64(v)/(1<<30))},
 "mem":func(v *uint64)string{if v==nil{return "нет данных"};return formatMetric(float64(*v)/(1<<20))},
 "u":func(v *uint64)string{if v==nil{return "нет данных"};return formatMetric(float64(*v))},
 "f":func(v *float64)string{if v==nil{return "нет данных"};return formatMetric(*v)},
}).Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>AIONET / Infrastructure</title><link rel="stylesheet" href="/admin.css"></head><body>
<nav><a href="/status">Обзор</a> · <a href="/">Источники</a> · <a href="/reviews">Заявки</a> · <a href="/ops">Обновить отчёт</a></nav>
<h1>AIONET / Инфраструктура</h1><p>Версия {{.Release}} · снимок {{.ObservedAt.Format "02.01.2006 15:04:05 MST"}}</p>
{{if .Stale}}<p role="alert"><strong>Устаревшие данные: снимок старше 5 минут. Не используйте для оперативного управления.</strong></p>{{end}}
<h2>Сервисы</h2><table border="1"><thead><tr><th>Сервис</th><th>Состояние</th><th>CPU, ядер</th><th>RAM, MiB</th><th>Лимит, MiB</th><th>Задачи</th><th>IO PSI %</th><th>OOM</th></tr></thead><tbody>{{range .Units}}<tr><td>{{.Name}}</td><td>{{.Loaded}} / {{.Active}}</td><td>{{f .CPUCores}}</td><td>{{mem .MemoryBytes}}</td><td>{{mem .MemoryLimit}}</td><td>{{u .Tasks}}</td><td>{{f .IOPressure}}</td><td>{{u .OOMKills}}</td></tr>{{end}}</tbody></table>
<h2>Диски</h2><table border="1"><tr><th>Раздел</th><th>Всего GiB</th><th>Доступно GiB</th><th>Резерв</th></tr>{{range .Disks}}<tr><td>{{.Path}}</td><td>{{gib .Total}}</td><td>{{gib .Available}}</td><td>{{if .ReserveOK}}достаточно{{else}}низкий{{end}}</td></tr>{{end}}</table>
<h2>Индекс и очередь</h2>{{with .Corpus}}<p>Опубликовано: {{.Published}} · документов: {{.Documents}} · заданий: {{.Jobs}} · outbox: {{.Outbox}} · PostgreSQL: {{gib .Postgres}} GiB</p>{{else}}<p>Данные PostgreSQL недоступны. Это не означает пустой индекс.</p>{{end}}
<h2>Экономика</h2><p>Расходы: {{.Scenario.Monthly}} ₽/мес · цель: {{.Scenario.Target}} документов · бюджет диска: {{gib .Scenario.Budget}} GiB</p><p>На 1000 опубликованных документов в месяц: {{f .Scenario.Cost}} ₽. Байт PostgreSQL на документ: {{f .Scenario.BytesPer}}. Прогноз объёма PostgreSQL: {{integer .Scenario.Projected}} байт. Дисковый предел PostgreSQL: {{integer .Scenario.Ceiling}} документов.</p><p>Линейный сценарий только по PostgreSQL. Manticore, WAL, резервные копии, рост нагрузки и фактическая максимальная ёмкость не учтены.</p>
<h2>Обслуживание</h2><p>Снимок обновляется командой ops_snapshot.py. Изменение лимитов: ops_limits.py. Установка, обновление, резервное копирование и восстановление — только через проверенные операторские процедуры. Веб-панель не исполняет команды.</p></body></html>`))
func formatMetric(v float64)string{return strconv.FormatFloat(v,'f',2,64)}
func serveOps(w http.ResponseWriter,path string){
 s,e:=LoadOps(path,time.Now());if e!=nil{
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(503)
 w.Write([]byte("<!doctype html><html lang='ru'><meta charset='utf-8'><link rel='stylesheet' href='/admin.css'><title>Инфраструктура</title><main><h1>Снимок инфраструктуры недоступен</h1><p>Соберите защищённый снимок командой ops_snapshot.py на сервере. Отсутствие данных не означает отсутствие ошибок.</p><a href='/status'>К обзору</a></main></html>"));return
 }
 var b bytes.Buffer
 if opsLayout.Execute(&b,s)!=nil||b.Len()>256<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
