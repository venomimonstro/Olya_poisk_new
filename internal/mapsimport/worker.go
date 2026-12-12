package mapsimport
import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "math"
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
func(a API)Plan(ctx context.Context,c maps.City,rubric string)(string,[]string,error){return a.plan(ctx,c,"",rubric)}
func(a API)plan(ctx context.Context,c maps.City,region,rubric string)(string,[]string,error){
 if region==""{r,e:=a.get(ctx,"/2.0/region/search",url.Values{"q":{c.Name}});if e!=nil{return "",nil,e}
 for _,raw:=range r.Result.Items{var v struct{ID ID;Name string};if json.Unmarshal(raw,&v)==nil&&strings.EqualFold(strings.TrimSpace(v.Name),c.Name){if region!=""&&region!=string(v.ID){return "",nil,errors.New("Неоднозначный регион 2ГИС")};region=string(v.ID)}}
 if region==""{return "",nil,errors.New("Регион 2ГИС не найден по точному названию")}}
 if rubric!=""{if !digits.MatchString(rubric){return "",nil,ErrRow};return region,[]string{rubric},nil}
 r,e:=a.get(ctx,"/2.0/catalog/rubric/list",url.Values{"region_id":{region},"page_size":{"10000"},"fields":{"items.rubrics"}});if e!=nil{return "",nil,e}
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
 var pending bool;var message string;if e:=db.QueryRowContext(ctx,"SELECT pending,message FROM business.map_sync_state()").Scan(&pending,&message);e!=nil{return e};if pending{return SyncCities(ctx,db,strings.TrimSpace(key))}
 var j Job;e:=j.Scan(db.QueryRowContext(ctx,"SELECT "+JobFields+" FROM business.map_api_next()"));if errors.Is(e,sql.ErrNoRows){return nil};if e!=nil{return e}
 city,regionID,e:=maps.LookupCity(ctx,db,j.City);if e!=nil{return e}
 a:=API{Key:strings.TrimSpace(key)}
 fail:=func(err error)error{var v bool;e:=db.QueryRowContext(ctx,"SELECT business.map_api_progress($1,$2,$3,0,0,0,false,$4)",j.ID,j.Index,j.Page,err.Error()).Scan(&v);return e}
 if j.Index>len(j.Rubrics)&&j.RegionID!=""{return fail(errors.New("Задание уже прошло все рубрики"))}
 if j.RegionID==""{
  region,rubrics,e:=a.plan(ctx,city,regionID,j.RubricID);if e!=nil{if providerBlocked(e){_,_=db.ExecContext(ctx,"SELECT business.map_pause_provider($1)",e.Error())};return fail(e)}
  var v bool;return db.QueryRowContext(ctx,"SELECT business.map_api_plan($1,$2,$3::text[])",j.ID,region,rubrics).Scan(&v)
 }
 if j.Index<1||j.Index>len(j.Rubrics){return fail(ErrRow)}
 raw,end,e:=a.Page(ctx,j.RegionID,j.Rubrics[j.Index-1],j.Page);if e!=nil{if providerBlocked(e){_,_ =db.ExecContext(ctx,"SELECT business.map_pause_provider($1)",e.Error())};return fail(e)}
 tx,e:=db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 n,d,e:=Import(ctx,tx,j.Source,city,"",raw);if e!=nil{tx.Rollback();return fail(errors.New("База отклонила пакет; проверьте источник и лимиты"))}
 var okProgress bool;e=tx.QueryRowContext(ctx,"SELECT business.map_api_progress($1,$2,$3,$4,$5,$6,$7,'')",j.ID,j.Index,j.Page,len(raw),n,d,end).Scan(&okProgress);if e!=nil{return e};if !okProgress{return nil};return tx.Commit()
}

type regionCity struct{ID string `json:"region_id"`;Name string `json:"name"`;Lat float64 `json:"lat"`;Lon float64 `json:"lon"`}
func boundsCenter(s string)(float64,float64,bool){
 // Bounds are WKT polygon coordinates from the Regions API. Use bbox midpoint
 // only for map display; imported branch coordinates remain the actual point.
 if len(s)>100000||!strings.HasPrefix(strings.ToUpper(s),"POLYGON("){return 0,0,false}
 text:=strings.NewReplacer("POLYGON","","polygon","","(", " ",")"," ").Replace(s);minX,maxX,minY,maxY:=180.0,-180.0,90.0,-90.0;n:=0
 for _,pair:=range strings.Split(text,","){v:=strings.Fields(pair);if len(v)!=2{return 0,0,false};x,e:=strconv.ParseFloat(v[0],64);y,f:=strconv.ParseFloat(v[1],64);if e!=nil||f!=nil||math.IsNaN(x)||math.IsNaN(y)||math.Abs(x)>180||math.Abs(y)>85{return 0,0,false};minX=math.Min(minX,x);maxX=math.Max(maxX,x);minY=math.Min(minY,y);maxY=math.Max(maxY,y);n++}
 if n<4||maxX-minX>180{return 0,0,false};return (minY+maxY)/2,(minX+maxX)/2,true
}
func SyncCities(ctx context.Context,db *sql.DB,key string)error{
 a:=API{Key:key};r,e:=a.get(ctx,"/2.0/region/list",url.Values{"country_code_filter":{"ru"},"type":{"region"},"fields":{"items.bounds,items.country_code,items.hidden"},"page_size":{"2000"}})
 cities:=[]regionCity{};msg:="";if e!=nil{msg=e.Error()}else if r.Result.Total>len(r.Result.Items){msg="API вернул неполный список регионов"}else{
 seen:=map[string]bool{};for _,raw:=range r.Result.Items{var v struct{ID ID;Name,Bounds string;Country string `json:"country_code"`;Hidden bool};if json.Unmarshal(raw,&v)!=nil||v.Country!="ru"||v.Hidden||v.ID==""||seen[string(v.ID)]{continue};name:=clean(v.Name,64);if name==""{continue};lat,lon,ok:=boundsCenter(v.Bounds);if c,found:=maps.FindCity(name);found{lat,lon,ok=c.Lat,c.Lon,true};if !ok{continue};seen[string(v.ID)]=true;cities=append(cities,regionCity{string(v.ID),name,lat,lon})}
 msg=fmt.Sprintf("Получено %d регионов с координатами из %d записей",len(cities),len(r.Result.Items))
 }
 raw,err:=json.Marshal(cities);if err!=nil{return err};var count int;return db.QueryRowContext(ctx,"SELECT business.map_sync_finish($1::jsonb,$2)",string(raw),msg).Scan(&count)
}

func providerBlocked(e error)bool{s:=e.Error();for _,n:=range []string{"401","403","429"}{if strings.Contains(s,"HTTP "+n)||strings.Contains(s,"code "+n){return true}};return false}
