package sourceadmin

import (
 "bytes"
 "context"
 "html/template"
 "net/http"
 "sort"
 "strings"
 "time"
)

type BlockedHost struct{Host,Reason string; Recorded time.Time}
type SafetyBackend interface{BlockedHosts(context.Context,string)([]BlockedHost,error)}
type SafetyWriter interface{BlockHosts(context.Context,string,string)(int64,error)}

func parseBlockedHosts(raw string)([]string,error){
 if len(raw)>16384{return nil,ErrInvalid}
 seen:=map[string]bool{};var out []string
 for _,line:=range strings.Split(raw,"\n"){
  h:=strings.TrimSpace(strings.ToLower(line));if h==""{continue}
  if strings.ContainsAny(h,"/:?#@*\\")||strings.HasSuffix(h,"."){return nil,ErrInvalid}
  n,e:=NormalizeOrigin("https://"+h);if e!=nil{return nil,ErrInvalid}
  h=strings.TrimPrefix(strings.TrimPrefix(n,"https://"),"www.")
  if !seen[h]{seen[h]=true;out=append(out,h);if len(out)>50{return nil,ErrInvalid}}
 }
 if len(out)==0{return nil,ErrInvalid};sort.Strings(out);return out,nil
}
func(s Store) BlockHosts(ctx context.Context,raw,reason string)(int64,error){
 hosts,e:=parseBlockedHosts(raw);if e!=nil||s.DB==nil||!validReason(reason){return 0,ErrInvalid}
 var n int64;e=s.DB.QueryRowContext(ctx,"SELECT crawl.operator_block_hosts($1::text[],$2)",hosts,strings.TrimSpace(reason)).Scan(&n);return n,e
}
func(s Store) BlockedHosts(ctx context.Context,after string)([]BlockedHost,error){
 if s.DB==nil||len(after)>253{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT host,reason,recorded_at FROM crawl.list_blocked_hosts($1)",after)
 if e!=nil{return nil,e};defer rows.Close()
 var out []BlockedHost
 for rows.Next(){var v BlockedHost;if e=rows.Scan(&v.Host,&v.Reason,&v.Recorded);e!=nil{return nil,e};if len(out)>=100{return nil,ErrInvalid};out=append(out,v)}
 return out,rows.Err()
}
var safetyLayout=template.Must(template.New("safety").Parse(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AIONET — Стоп-лист</title><link rel="stylesheet" href="/admin.css"></head><body><main><nav><a href="/">Источники</a> · <a href="/status">Обзор</a></nav><h1>Локальный стоп-лист</h1><p>Не является официальной выгрузкой Роскомнадзора. Домены отображаются без активных ссылок. Включает локальный карантин; это не утверждение о юридическом статусе всего домена.</p>{{if .CanWrite}}<h2>Добавить в стоп-лист</h2><form method="post" action="/safety"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>До 50 доменов, по одному на строку (без URL и масок)<textarea name="hosts" rows="5" maxlength="16384" required></textarea></label><label>Основание проверки<input name="reason" maxlength="1024" required></label><label><input type="checkbox" name="reviewed" value="yes" required>Подтверждаю проверку и необходимость ограничения всего домена</label><button>Запретить обход и показ в выдаче</button></form>{{end}}<h2>Запрещённые и карантинные источники</h2><table><tr><th>Домен</th><th>Основание</th><th>Дата (UTC)</th></tr>{{range .Rows}}<tr><td>{{.Host}}</td><td>{{.Reason}}</td><td>{{.Recorded.UTC.Format "02.01.2006 15:04"}}</td></tr>{{else}}<tr><td colspan="3">Локальных записей нет.</td></tr>{{end}}</table><p><a href="/safety">Первая страница</a>{{if .Next}} · <a href="/safety?after={{.Next}}">Следующая страница</a>{{end}}</p></main></body></html>`))
func(h *Admin) serveSafety(w http.ResponseWriter,ctx context.Context,after string){
 if len(after)>253||strings.ContainsAny(after," /\\?&#\r\n"){w.WriteHeader(400);return}
 s,ok:=h.store.(SafetyBackend);if !ok{w.WriteHeader(503);return}
 rows,e:=s.BlockedHosts(ctx,after);if e!=nil{w.WriteHeader(503);return}
 _,canWrite:=h.store.(SafetyWriter)
 data:=struct{Rows []BlockedHost;Next,CSRF string;CanWrite bool}{Rows:rows,CSRF:h.csrf,CanWrite:canWrite};if len(rows)==100{data.Next=rows[99].Host}
 var b bytes.Buffer
 if e=safetyLayout.Execute(&b,data);e!=nil||b.Len()>256<<10{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
