package sourceadmin

import (
 "context"
 "strings"
)

type MassImporter interface{
 ImportReviewed(context.Context,string,string,int)([]Imported,[]BulkResult,error)
}

// Registration, approval of new sites, and bounded root seeding are one
// transaction. Existing origin permissions are never overwritten.
func(s Store) ImportReviewed(ctx context.Context,raw,reason string,limit int)([]Imported,[]BulkResult,error){
 origins,e:=ParseImport(raw)
 if e!=nil||s.DB==nil||!validReason(reason)||limit<1||limit>10000{return nil,nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT origin,id,created,seed_status FROM crawl.import_source_batch($1::text[],$2,true,$3)",origins,strings.TrimSpace(reason),limit)
 if e!=nil{return nil,nil,e};defer rows.Close()
 out:=make([]Imported,0,len(origins));var bulk []BulkResult
 for rows.Next(){
  var x Imported;var status string
  if e=rows.Scan(&x.Origin,&x.ID,&x.Created,&status);e!=nil{return nil,nil,e}
  if len(out)>=len(origins)||x.ID<1||x.Origin!=origins[len(out)]{return nil,nil,ErrInvalid}
  out=append(out,x)
  if !x.Created{if status!="existing"{return nil,nil,ErrInvalid};continue}
  v:=BulkResult{ID:x.ID,Origin:x.Origin}
  switch status{case "blocked":v.Status="Добавлен без допуска: локальный стоп-лист";case "queued":v.Status="Добавлен, главная страница в очереди";case "capacity":v.Status="Допущен; очередь заполнена, запуск требуется позже";default:return nil,nil,ErrInvalid}
  bulk=append(bulk,v)
 }
 if e=rows.Err();e!=nil{return nil,nil,e};if len(out)!=len(origins){return nil,nil,ErrInvalid};return out,bulk,nil
}
