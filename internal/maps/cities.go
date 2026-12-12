package maps
import("context";"database/sql")
type City struct{Code,Name string;Lat,Lon float64}
var Cities=[]City{
 {"moscow","Москва",55.7558,37.6173},{"spb","Санкт-Петербург",59.9343,30.3351},{"kazan","Казань",55.7961,49.1064},{"ekaterinburg","Екатеринбург",56.8389,60.6057},{"novosibirsk","Новосибирск",55.0084,82.9357},{"krasnodar","Краснодар",45.0355,38.9753},{"samara","Самара",53.1959,50.1002},{"rostov","Ростов-на-Дону",47.2357,39.7015},{"volgograd","Волгоград",48.708,44.5133},{"nizhny","Нижний Новгород",56.3269,44.0059},{"ufa","Уфа",54.7388,55.9721},{"perm","Пермь",58.0105,56.2502},{"chelyabinsk","Челябинск",55.1644,61.4368},{"voronezh","Воронеж",51.6608,39.2003},
}
type Category struct{Code,Name string}
var Categories=[]Category{{"food","Кафе и рестораны"},{"shop","Магазины"},{"auto","Авто и мото"},{"health","Здоровье"},{"beauty","Красота"},{"education","Образование"},{"sport","Спорт"},{"hotel","Отели"},{"finance","Финансы"},{"service","Услуги"},{"office","Офисы"},{"other","Другое"}}
func FindCity(code string)(City,bool){for _,c:=range Cities{if c.Code==code||c.Name==code{return c,true}};return City{},false}
func ValidCategory(code string)bool{if code==""{return true};for _,c:=range Categories{if c.Code==code{return true}};return false}

func LoadCities(ctx context.Context,db *sql.DB)([]City,error){
 rows,e:=db.QueryContext(ctx,"SELECT code,name,lat,lon FROM business.map_city_list()");if e!=nil{return nil,e};defer rows.Close();var out []City
 for rows.Next(){var c City;if e=rows.Scan(&c.Code,&c.Name,&c.Lat,&c.Lon);e!=nil{return nil,e};out=append(out,c)};return out,rows.Err()
}
func LookupCity(ctx context.Context,db *sql.DB,code string)(City,string,error){
 var c City;var rid string;e:=db.QueryRowContext(ctx,"SELECT code,name,lat,lon,region_id FROM business.map_city_list() WHERE code=$1 OR name=$1 ORDER BY (code=$1) DESC LIMIT 1",code).Scan(&c.Code,&c.Name,&c.Lat,&c.Lon,&rid);return c,rid,e
}
func(s Searcher) Cities(ctx context.Context)([]City,error){return LoadCities(ctx,s.DB)}
