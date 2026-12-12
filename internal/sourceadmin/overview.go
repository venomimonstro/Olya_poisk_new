package sourceadmin

import (
 "bytes"
 "context"
 "html/template"
 "net/http"
 "time"
)

var overviewLayout=template.Must(template.New("overview").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AIONET / Обзор</title><link rel="stylesheet" href="/admin.css"></head><body><header><h1>AIONET / Обзор</h1><p>Закрытая панель управления</p></header><main><nav><a href="/index-stats">Статистика индекса</a><a href="/project">Аналитика проекта</a><a href="/project-settings">Настройки / скрипты</a><a href="/status">Обзор</a><a href="/">Источники</a><a href="/reviews">Webmaster</a><a href="/ops">Инфраструктура</a><a href="http://127.0.0.1:8080/" target="_blank" rel="noopener noreferrer">Поиск</a></nav><section><h2>Готовность</h2><p>Политика публикации: {{if .Ready}}<strong class="ok">готова</strong>{{else}}<strong class="warn">недоступна</strong>{{end}}</p><p>Проверка /readyz не подтверждает работоспособность всего индекса или безопасность публичного запуска.</p>{{if .Snapshot}}<p>Релиз: {{.Snapshot.Release}} · снимок {{.Snapshot.ObservedAt.Format "02.01.2006 15:04:05 MST"}}</p>{{if .Snapshot.Stale}}<p class="warn">Снимок устарел — обновите его.</p>{{end}}<h2>Службы</h2><div class="tiles">{{range .Snapshot.Units}}<section><h3>{{.Name}}</h3><p>{{.Loaded}} / {{.Active}}</p></section>{{end}}</div>{{with .Snapshot.Corpus}}<h2>Индекс и очередь</h2><div class="tiles"><section>Опубликовано<strong>{{.Published}}</strong></section><section>Документов<strong>{{.Documents}}</strong></section><section>Заданий<strong>{{.Jobs}}</strong></section><section>Outbox<strong>{{.Outbox}}</strong></section></div>{{end}}{{else}}<p>Нет актуального снимка инфраструктуры. Неизвестное состояние не считается исправным.</p>{{end}}</section><section><h2>Управление</h2><p><a href="/">Импорт и разрешение источников</a> · <a href="/reviews">Модерация сайтов</a> · <a href="/ops">Диск, CPU, RAM и экономика</a></p><p>AI, SMTP, платежи, карты и внешние API включаются отдельно после настройки и приёмки. Панель не отображает ключи и не исполняет произвольные команды.</p></section></main></body></html>`))

func(h *Admin) serveOverview(w http.ResponseWriter,ctx context.Context){
 p:=struct{Ready bool;Snapshot *OpsSnapshot}{Ready:searchPolicyReady(ctx,nil)}
 if h.opsPath!=""{if s,e:=LoadOps(h.opsPath,time.Now());e==nil{p.Snapshot=&s}}
 var b bytes.Buffer
 if overviewLayout.Execute(&b,p)!=nil||b.Len()>256<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 w.Write(b.Bytes())
}
