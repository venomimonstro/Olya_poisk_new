package mapsimport
import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/maps"
)
var digits=regexp.MustCompile(`^[0-9]{1,20}$`)
type ID string
func(i *ID)UnmarshalJSON(b []byte)error{
 s:=strings.Trim(string(b),"\"");if !digits.MatchString(s){return ErrRow};*i=ID(s);return nil
}
type Job struct{ID,Source int64;City,RegionID,RubricID,State,Message string;Rubrics []string;Index,Page int;Scanned,Imported,Discovered int64}
const JobFields="id,source_id,city,region_id,rubric_id,to_json(rubric_ids)::text,rubric_index,page,state,scanned,imported,discovered,message"
type scanner interface{Scan(...any)error}
func(j *Job)Scan(s scanner)error{var raw string;if e:=s.Scan(&j.ID,&j.Source,&j.City,&j.RegionID,&j.RubricID,&raw,&j.Index,&j.Page,&j.State,&j.Scanned,&j.Imported,&j.Discovered,&j.Message);e!=nil{return e};return json.Unmarshal([]byte(raw),&j.Rubrics)}
type API struct{Key string;Client *http.Client}
type response struct{Meta struct{Code int};Result struct{Items []json.RawMessage;Total int}}
func(a API)get(ctx context.Context,path string,v url.Values)(response,error){
 var out response
 if len(a.Key)<8||len(a.Key)>256{return out,errors.New("Ключ API 2ГИС не настроен")}
 v.Set("key",a.Key);v.Set("locale","ru_RU")
 req,e:=http.NewRequestWithContext(ctx,"GET","https://catalog.api.2gis.com"+path+"?"+v.Encode(),nil);if e!=nil{return out,errors.New("Ошибка запроса API")}
 req.Header.Set("User-Agent","AIONET Maps/1.0");req.Header.Set("Accept","application/json")
 client:=a.Client;if client==nil{client=&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
 r,e:=client.Do(req);if e!=nil{return out,errors.New("Сетевой сбой API 2ГИС; возобновите задание после проверки")};defer r.Body.Close()
 if r.StatusCode!=200{return out,fmt.Errorf("2ГИС HTTP %d; импорт остановлен",r.StatusCode)}
 b,e:=io.ReadAll(io.LimitReader(r.Body,16<<20+1));if e!=nil||len(b)>16<<20||json.Unmarshal(b,&out)!=nil{return out,errors.New("Некорректный ответ API 2ГИС")}
 if out.Meta.Code!=200{return out,fmt.Errorf("2ГИС API code %d; импорт остановлен",out.Meta.Code)}
 return out,nil
}
func(a API)Plan(ctx context.Context,c maps.City,rubric string)(string,[]string,error){
 r,e:=a.get(ctx,"/2.0/region/search",url.Values{"q":{c.Name}});if e!=nil{return "",nil,e}
 region:="";for _,raw:=range r.Result.Items{var v struct{ID ID;Name string};if json.Unmarshal(raw,&v)==nil&&strings.EqualFold(strings.TrimSpace(v.Name),c.Name){if region!=""&&region!=string(v.ID){return "",nil,errors.New("Неоднозначный регион 2ГИС")};region=string(v.ID)}}
 if region==""{return "",nil,errors.New("Регион 2ГИС не найден по точному названию")}
 if rubric!=""{if !digits.MatchString(rubric){return "",nil,ErrRow};return region,[]string{rubric},nil}
 r,e=a.get(ctx,"/2.0/catalog/rubric/list",url.Values{"region_id":{region},"page_size":{"10000"},"fields":{"items.rubrics"}});if e!=nil{return "",nil,e}
 ids:=[]string{};seen:=map[string]bool{}
 type rubricNode struct{ID ID;Type string;Rubrics []rubricNode};var walk func(rubricNode,int);walk=func(v rubricNode,depth int){if depth>8{return};if v.Type=="rubric"&&v.ID!=""&&!seen[string(v.ID)]{ids=append(ids,string(v.ID));seen[string(v.ID)]=true};for _,child:=range v.Rubrics{walk(child,depth+1)}};for _,raw:=range r.Result.Items{var v rubricNode;if json.Unmarshal(raw,&v)==nil{walk(v,0)}}
 if len(ids)==0||len(ids)>10000{return "",nil,errors.New("Список рубрик пуст или недоступен по ключу")}
 return region,ids,nil
}
func(a API)Page(ctx context.Context,region,rubric string,page int)([]json.RawMessage,bool,error){
 if !digits.MatchString(region)||!digits.MatchString(rubric)||page<1||page>1000000{return nil,false,ErrRow}
 r,e:=a.get(ctx,"/3.0/items",url.Values{"region_id":{region},"rubric_id":{rubric},"type":{"branch"},"page":{strconv.Itoa(page)},"page_size":{"50"},"fields":{"items.point,items.rubrics,items.org,items.contact_groups,items.schedule,items.description,items.region_id"}})
 if e!=nil{return nil,false,e};n:=len(r.Result.Items)
 if n>50{return nil,false,ErrRow};if r.Result.Total==0&&n>0{return nil,false,errors.New("API не вернул общий размер выдачи") }
 if n==0&&r.Result.Total>(page-1)*50{return nil,false,errors.New("API вернул неполную страницу; продолжение требует проверки")}
 // Never silently advance on truncated pages when the server reports more.
 if n<50&&r.Result.Total>(page-1)*50+n{return nil,false,errors.New("Ограничение выдачи API; импорт остановлен")}
 return r.Result.Items,n==0||page*50>=r.Result.Total||n<50,nil
}
type DBTX interface{QueryRowContext(context.Context,string,...any)*sql.Row}
func Import(ctx context.Context,db DBTX,source int64,city maps.City,category string,raw []json.RawMessage)(int,int,error){
 if len(raw)>100||source<1||!maps.ValidCategory(category){return 0,0,ErrRow}
 rows:=[]Row{};hosts:=[]string{};seen:=map[string]bool{};now:=time.Now()
 for _,v:=range raw{r,e:=Parse(v,city,category,now);if e!=nil||seen[r.Branch]{continue};seen[r.Branch]=true;rows=append(rows,r);if r.Host!=""{hosts=append(hosts,r.Host)}}
 if len(rows)==0{return 0,0,nil}
 data,e:=json.Marshal(rows);if e!=nil{return 0,0,e};var imported,discovered int
 if e=db.QueryRowContext(ctx,"SELECT business.map_import_batch($1,$2,$3,$4::jsonb)",source,city.Code,category,string(data)).Scan(&imported);e!=nil{return 0,0,e}
 if len(hosts)>0{if e=db.QueryRowContext(ctx,"SELECT business.map_discover_hosts($1::text[])",hosts).Scan(&discovered);e!=nil{return 0,0,e}}
 return imported,discovered,nil
}
func Step(ctx context.Context,db *sql.DB,key string)error{
 var j Job;e:=j.Scan(db.QueryRowContext(ctx,"SELECT "+JobFields+" FROM business.map_api_next()"));if errors.Is(e,sql.ErrNoRows){return nil};if e!=nil{return e}
 city,ok:=maps.FindCity(j.City);if !ok{return ErrRow}
 a:=API{Key:strings.TrimSpace(key)}
 fail:=func(err error)error{var v bool;e:=db.QueryRowContext(ctx,"SELECT business.map_api_progress($1,$2,$3,0,0,0,false,$4)",j.ID,j.Index,j.Page,err.Error()).Scan(&v);return e}
 if j.Index>len(j.Rubrics)&&j.RegionID!=""{return fail(errors.New("Задание уже прошло все рубрики"))}
 if j.RegionID==""{
  region,rubrics,e:=a.Plan(ctx,city,j.RubricID);if e!=nil{return fail(e)}
  var v bool;return db.QueryRowContext(ctx,"SELECT business.map_api_plan($1,$2,$3::text[])",j.ID,region,rubrics).Scan(&v)
 }
 if j.Index<1||j.Index>len(j.Rubrics){return fail(ErrRow)}
 raw,end,e:=a.Page(ctx,j.RegionID,j.Rubrics[j.Index-1],j.Page);if e!=nil{return fail(e)}
 tx,e:=db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 n,d,e:=Import(ctx,tx,j.Source,city,"",raw);if e!=nil{tx.Rollback();return fail(errors.New("База отклонила пакет; проверьте источник и лимиты"))}
 var okProgress bool;e=tx.QueryRowContext(ctx,"SELECT business.map_api_progress($1,$2,$3,$4,$5,$6,$7,'')",j.ID,j.Index,j.Page,len(raw),n,d,end).Scan(&okProgress);if e!=nil{return e};if !okProgress{return nil};return tx.Commit()
}
