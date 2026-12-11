package sourceadmin

import (
 "context"
 "fmt"
 "log"
 "net/url"
 "strings"
)

type sourceVersion struct{ID,Version int64}
type BulkResult struct{ID int64;Origin,Status string}

// All submitted IDs are versioned and must belong to the rendered set.
// This limits each mutation to 200 explicit sites and prevents silently
// approving a newly added site that was never shown to the operator.
func parseBulk(v url.Values)([]sourceVersion,string,int,string,error){
 for k,values:=range v{
  switch k{
  case "visible","selected":if len(values)>200{return nil,"",0,"",ErrInvalid}
  case "csrf","action","limit","reason","reviewed":if len(values)!=1{return nil,"",0,"",ErrInvalid}
  default:return nil,"",0,"",ErrInvalid
  }
 }
 action:=v.Get("action")
 if action!="start_selected"&&action!="start_all"&&action!="block_selected"&&action!="block_all"{return nil,"",0,"",ErrInvalid}
 if v.Get("reviewed")!="yes"{return nil,"",0,"",ErrInvalid}
 limit,e:=intParam(v.Get("limit"));reason:=strings.TrimSpace(v.Get("reason"))
 if e!=nil||limit<1||limit>10000||!validReason(reason){return nil,"",0,"",ErrInvalid}
 parse:=func(raw string)(sourceVersion,error){
  a,b,ok:=strings.Cut(raw,":");id,e:=intParam(a);version,f:=intParam(b)
  if !ok||e!=nil||f!=nil||id<1||version<1{return sourceVersion{},ErrInvalid};return sourceVersion{id,version},nil
 }
 visible:=map[int64]int64{}
 for _,raw:=range v["visible"]{x,e:=parse(raw);if e!=nil||visible[x.ID]!=0{return nil,"",0,"",ErrInvalid};visible[x.ID]=x.Version}
 chosen:=v["selected"];if action=="start_all"||action=="block_all"{chosen=v["visible"]}
 if len(chosen)<1||len(chosen)>200{return nil,"",0,"",ErrInvalid}
 out:=make([]sourceVersion,0,len(chosen));seen:=map[int64]bool{}
 for _,raw:=range chosen{x,e:=parse(raw);if e!=nil||seen[x.ID]||visible[x.ID]!=x.Version{return nil,"",0,"",ErrInvalid};seen[x.ID]=true;out=append(out,x)}
 return out,action,int(limit),reason,nil
}

func activateSource(ctx context.Context,s AdminBackend,x sourceVersion,limit int,reason string)BulkResult{
 r:=BulkResult{ID:x.ID}
 rows,e:=s.List(ctx,x.ID-1,1)
 if e!=nil{log.Printf("source %d read: %v",x.ID,e);r.Status="Ошибка чтения источника";return r}
 if len(rows)!=1||rows[0].ID!=x.ID{r.Status="Источник не найден";return r}
 site:=rows[0];r.Origin=site.Origin
 if site.PolicyVersion!=x.Version{r.Status="Версия изменилась: обновите список";return r}
 version:=site.PolicyVersion
 if !site.Allowed||!site.IndexApproved||site.DiscoveryLimit!=limit{
  version,e=s.Policy(ctx,x.ID,x.Version,true,limit,reason)
  if e!=nil{log.Printf("source %d approval: %v",x.ID,e);r.Status="Допуск не выполнен";return r}
 }
 state,e:=s.Seed(ctx,x.ID,version,site.Origin+"/","page",reason)
 if e!=nil{log.Printf("source %d seed: %v",x.ID,e);r.Status="Допуск выполнен, но постановка в очередь не удалась; повторите запуск";return r}
 switch state{
 case "queued":r.Status="Главная страница в очереди; краулер обнаружит ссылки и sitemap"
 case "already_known":r.Status="Главная страница уже известна краулеру; проверьте состояние очереди"
 case "capacity":r.Status="Допущен, но очередь или лимит заполнены; повторите запуск позже"
 case "not_eligible":r.Status="Допущен, но URL не прошёл правила постановки в очередь"
 default:r.Status=fmt.Sprintf("Неизвестный результат постановки: %s",state)
 }
 return r
}
func runBulk(ctx context.Context,s AdminBackend,items []sourceVersion,action string,limit int,reason string)[]BulkResult{
 out:=make([]BulkResult,0,len(items))
 for _,x:=range items{
  if ctx.Err()!=nil{out=append(out,BulkResult{ID:x.ID,Status:"Не обработан: время операции истекло"});continue}
  if action=="block_selected"||action=="block_all"{
   r:=BulkResult{ID:x.ID}
   rows,e:=s.List(ctx,x.ID-1,1)
   if e!=nil||len(rows)!=1||rows[0].ID!=x.ID||rows[0].PolicyVersion!=x.Version{r.Status="Источник изменился или недоступен: обновите список"}else{
    r.Origin=rows[0].Origin
    if _,e:=s.Policy(ctx,x.ID,x.Version,false,rows[0].DiscoveryLimit,reason);e!=nil{log.Printf("source %d block: %v",x.ID,e);r.Status="Блокировка не выполнена: обновите список"}else{r.Status="Обход запрещён, источник исключён из выдачи"}
   }
   out=append(out,r)
  }else{out=append(out,activateSource(ctx,s,x,limit,reason))}
 }
 return out
}

 // A manual import is an explicit operator action. Existing registrations
 // retain their previous policy (including deliberate blocks).
func activateImported(ctx context.Context,s AdminBackend,rows []Imported,limit int,reason string)[]BulkResult{
 out:=make([]BulkResult,0,len(rows))
 for _,row:=range rows{
  if !row.Created{continue}
  if ctx.Err()!=nil{out=append(out,BulkResult{ID:row.ID,Origin:row.Origin,Status:"Добавлен; запуск не выполнен: истекло время операции"});continue}
  sites,e:=s.List(ctx,row.ID-1,1)
  if e!=nil||len(sites)!=1||sites[0].ID!=row.ID||sites[0].Origin!=row.Origin{out=append(out,BulkResult{ID:row.ID,Origin:row.Origin,Status:"Добавлен; не удалось прочитать политику"});continue}
  out=append(out,activateSource(ctx,s,sourceVersion{row.ID,sites[0].PolicyVersion},limit,reason))
 }
 return out
}
