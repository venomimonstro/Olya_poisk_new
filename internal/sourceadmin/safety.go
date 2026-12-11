package sourceadmin

import (
 "bytes"
 "context"
 "html/template"
 "net/http"
 "strings"
 "time"
)

type BlockedHost struct{Host,Reason string; Recorded time.Time}
type SafetyBackend interface{BlockedHosts(context.Context,string)([]BlockedHost,error)}
func(s Store) BlockedHosts(ctx context.Context,after string)([]BlockedHost,error){
 if s.DB==nil||len(after)>253{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT host,reason,recorded_at FROM crawl.list_blocked_hosts($1)",after)
 if e!=nil{return nil,e};defer rows.Close()
 var out []BlockedHost
 for rows.Next(){var v BlockedHost;if e=rows.Scan(&v.Host,&v.Reason,&v.Recorded);e!=nil{return nil,e};if len(out)>=100{return nil,ErrInvalid};out=append(out,v)}
 return out,rows.Err()
}
var safetyLayout=template.Must(template.New("safety").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AIONET — Стоп-лист</title><link rel="stylesheet" href="/admin.css"></head><body><main><nav><a href="/">Источники</a> · <a href="/status">Обзор</a></nav><h1>Локальный стоп-лист</h1><p>Не является официальной выгрузкой Роскомнадзора. Домены отображаются без активных ссылок. Управление — через проверенный операторский импорт на сервере.</p><table><tr><th>Домен</th><th>Основание</th><th>Дата (UTC)</th></tr>{{range .Rows}}<tr><td>{{.Host}}</td><td>{{.Reason}}</td><td>{{.Recorded.UTC.Format "02.01.2006 15:04"}}</td></tr>{{else}}<tr><td colspan="3">Локальных записей нет.</td></tr>{{end}}</table><p><a href="/safety">Первая страница</a>{{if .Next}} · <a href="/safety?after={{.Next}}">Следующая страница</a>{{end}}</p></main></body></html>`))
func(h *Admin) serveSafety(w http.ResponseWriter,ctx context.Context,after string){
 if len(after)>253||strings.ContainsAny(after," /\\?&#\r\n"){w.WriteHeader(400);return}
 s,ok:=h.store.(SafetyBackend);if !ok{w.WriteHeader(503);return}
 rows,e:=s.BlockedHosts(ctx,after);if e!=nil{w.WriteHeader(503);return}
 data:=struct{Rows []BlockedHost;Next string}{Rows:rows};if len(rows)==100{data.Next=rows[99].Host}
 var b bytes.Buffer
 if e=safetyLayout.Execute(&b,data);e!=nil||b.Len()>256<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
