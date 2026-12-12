package sourceadmin
import(
 "bytes"
 "context"
 _ "embed"
 "encoding/json"
 "html/template"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/maps"
 "github.com/venomimonstro/Olya_poisk_new/internal/mapsimport"
)
type MapSource struct{ID int64;Label,Rights string;Approved bool;Until time.Time}
type MapCount struct{City string;Branches,Websites int64}
type MapsAdminPage struct{CSRF,Message,SyncMessage string;SyncPending bool;Cities []maps.City;Categories []maps.Category;Sources []MapSource;Jobs []mapsimport.Job;Counts []MapCount}
type MapsAdminBackend interface{MapsAdmin(context.Context)(MapsAdminPage,error);MapsAction(context.Context,string,int64,string,string,string,string)(int64,error);MapsImport(context.Context,int64,maps.City,string,[]json.RawMessage)(int,int,error);MapCity(context.Context,string)(maps.City,error)}
func(s Store) MapsAdmin(ctx context.Context)(MapsAdminPage,error){
 var p MapsAdminPage
 var e error;p.Cities,e=maps.LoadCities(ctx,s.DB);if e!=nil{return p,e}
 if e=s.DB.QueryRowContext(ctx,"SELECT pending,message FROM business.map_sync_state()").Scan(&p.SyncPending,&p.SyncMessage);e!=nil{return p,e}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,label,approved,rights_reference,approved_until FROM business.map_sources()");if e!=nil{return p,e}
 for rows.Next(){var v MapSource;if e=rows.Scan(&v.ID,&v.Label,&v.Approved,&v.Rights,&v.Until);e!=nil{rows.Close();return p,e};p.Sources=append(p.Sources,v)};e=rows.Err();rows.Close();if e!=nil{return p,e}
 rows,e=s.DB.QueryContext(ctx,"SELECT "+mapsimport.JobFields+" FROM business.map_api_list()");if e!=nil{return p,e}
 for rows.Next(){var v mapsimport.Job;if e=v.Scan(rows);e!=nil{rows.Close();return p,e};for _,c:=range p.Cities{if c.Code==v.City{v.City=c.Name;break}};p.Jobs=append(p.Jobs,v)};e=rows.Err();rows.Close();if e!=nil{return p,e}
 rows,e=s.DB.QueryContext(ctx,"SELECT region,branches,websites FROM business.map_counts()");if e!=nil{return p,e}
 for rows.Next(){var v MapCount;if e=rows.Scan(&v.City,&v.Branches,&v.Websites);e!=nil{rows.Close();return p,e};for _,c:=range p.Cities{if c.Code==v.City{v.City=c.Name;break}};p.Counts=append(p.Counts,v)};e=rows.Err();rows.Close();return p,e
}
func(s Store) MapsAction(ctx context.Context,action string,id int64,city,rubric,label,rights string)(int64,error){
 var v int64
 switch action{
 case "source":
  tx,e:=s.DB.BeginTx(ctx,nil);if e!=nil{return 0,e};defer tx.Rollback()
  if e=tx.QueryRowContext(ctx,"SELECT business.register_source($1,$2)",label,rights).Scan(&v);e!=nil{return 0,e}
  if _,e=tx.ExecContext(ctx,"SELECT business.review_source($1,true,365,$2)",v,rights);e!=nil{return 0,e};return v,tx.Commit()
 case "sync":_,e:=s.DB.ExecContext(ctx,"SELECT business.map_sync_request()");return 0,e
 case "start":e:=s.DB.QueryRowContext(ctx,"SELECT business.map_api_start($1,$2,$3)",id,city,rubric).Scan(&v);return v,e
 case "pause","resume":_,e:=s.DB.ExecContext(ctx,"SELECT business.map_api_control($1,$2)",id,action);return id,e
 case "revoke":_,e:=s.DB.ExecContext(ctx,"SELECT business.review_source($1,false,0,$2)",id,"Revoked by Maps operator");return id,e
 }
 return 0,ErrInvalid
}
func(s Store)MapCity(ctx context.Context,code string)(maps.City,error){c,_,e:=maps.LookupCity(ctx,s.DB,code);return c,e}
func(s Store) MapsImport(ctx context.Context,id int64,c maps.City,category string,raw []json.RawMessage)(int,int,error){
 tx,e:=s.DB.BeginTx(ctx,nil);if e!=nil{return 0,0,e};defer tx.Rollback()
 n,d,e:=mapsimport.Import(ctx,tx,id,c,category,raw);if e!=nil{return 0,0,e};if e=tx.Commit();e!=nil{return 0,0,e};return n,d,nil
}
//go:embed maps_admin.html
var mapsAdminHTML string
var mapsAdminLayout=template.Must(template.New("maps-admin").Funcs(template.FuncMap{"num":funnelNumber,"cityName":func(v string)string{if c,ok:=maps.FindCity(v);ok{return c.Name};return v}}).Parse(mapsAdminHTML))
func(h *Admin)serveMapsAdmin(w http.ResponseWriter,ctx context.Context){
 p:=MapsAdminPage{CSRF:h.csrf,Cities:maps.Cities,Categories:maps.Categories}
 if s,ok:=h.store.(MapsAdminBackend);ok{v,e:=s.MapsAdmin(ctx);if e==nil{p.Sources=v.Sources;p.Jobs=v.Jobs;p.Counts=v.Counts;p.Cities=v.Cities;p.SyncPending=v.SyncPending;p.SyncMessage=v.SyncMessage}else{p.Message="Не удалось прочитать каталог. Проверьте миграции."}}else{p.Message="Каталог недоступен."}
 var b bytes.Buffer;if mapsAdminLayout.Execute(&b,p)!=nil||b.Len()>1<<20{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.Write(b.Bytes())
}
var mapRubric=regexp.MustCompile(`^[0-9]{0,20}$`)
func(h *Admin)mapsOperation(w http.ResponseWriter,r *http.Request,ctx context.Context){
 s,ok:=h.store.(MapsAdminBackend);if !ok{w.WriteHeader(503);return}
 get:=r.PostForm.Get;a:=get("action");id,_:=strconv.ParseInt(get("id"),10,64)
 switch a{
 case "source":
  if !formFields(r,"csrf","action","label","rights","reviewed")||get("reviewed")!="yes"||!validReason(get("rights"))||!validReason(get("label"))||len(get("label"))>160{w.WriteHeader(400);return}
 case "sync":if !formFields(r,"csrf","action"){w.WriteHeader(400);return}
 case "start":
  if !formFields(r,"csrf","action","id","city","rubric")||id<1||!mapRubric.MatchString(get("rubric")){w.WriteHeader(400);return}
  if get("city")==""||len(get("city"))>64{w.WriteHeader(400);return}
 case "pause","resume","revoke":
  if !formFields(r,"csrf","action","id")||id<1{w.WriteHeader(400);return}
 case "import":
  if !formFields(r,"csrf","action","id","city","category","rows")||id<1||!maps.ValidCategory(get("category"))||len(get("rows"))>400000{w.WriteHeader(400);return}
  c,e:=s.MapCity(ctx,get("city"));if e!=nil||c.Code!=get("city"){w.WriteHeader(400);return}
  var raw []json.RawMessage;if json.Unmarshal([]byte(get("rows")),&raw)!=nil||len(raw)<1||len(raw)>100{w.WriteHeader(400);return}
  n,d,e:=s.MapsImport(ctx,id,c,get("category"),raw);if e!=nil{http.Error(w,"Пакет отклонён. Проверьте права источника и формат.",409);return}
  w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]int{"scanned":len(raw),"imported":n,"discovered":d});return
 default:w.WriteHeader(400);return
 }
 if _,e:=s.MapsAction(ctx,a,id,get("city"),get("rubric"),strings.TrimSpace(get("label")),strings.TrimSpace(get("rights")));e!=nil{http.Error(w,"Операция не выполнена. Проверьте источник и параметры.",409);return}
 http.Redirect(w,r,"/maps-admin",303)
}
