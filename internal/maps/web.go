package maps

import(
 "bytes"
 "context"
 _ "embed"
 "html/template"
 "math"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)
type NearbyFinder interface{Nearby(context.Context,Filter)([]Place,error)}
type Web struct{finder NearbyFinder;tiles bool;attribution string;slots chan struct{}}
func NewWeb(f NearbyFinder,tiles bool,attribution string)(*Web,error){
 if f==nil||len(attribution)>256||!utf8.ValidString(attribution)||strings.IndexFunc(attribution,unicode.IsControl)>=0||tiles&&strings.TrimSpace(attribution)==""||!tiles&&attribution!=""{return nil,ErrInvalid}
 return &Web{f,tiles,attribution,make(chan struct{},2)},nil
}
type Page struct{Filter Filter;Places []Place;Message,Attribution string;Tiles,Searched,OSM bool; Cities []City; Categories []Category; City string}
func(p Place) Distance()string{return strconv.FormatFloat(p.DistanceMeters/1000,'f',2,64)+" км"}
//go:embed map.html
var pageHTML string
//go:embed map.js
var javascript []byte
//go:embed map.css
var stylesheet []byte
var layout=template.Must(template.New("maps").Parse(pageHTML))
func(h *Web) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","strict-origin-when-cross-origin")
 w.Header().Set("Content-Security-Policy","default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' https://tile.openstreetmap.org; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
 w.Header().Set("Permissions-Policy","geolocation=(), camera=(), microphone=()")
 if r.Method!="GET"{w.Header().Set("Allow","GET");w.WriteHeader(405);return}
 if len(r.URL.RawQuery)>2048{w.WriteHeader(400);return}
 switch r.URL.Path{
 case "/assets/maps.js","/assets/maps.css":
  if r.URL.RawQuery!=""{w.WriteHeader(400);return}
  w.Header().Set("Cache-Control","public, max-age=3600")
  if r.URL.Path=="/assets/maps.js"{w.Header().Set("Content-Type","application/javascript; charset=utf-8");w.Write(javascript)}else{w.Header().Set("Content-Type","text/css; charset=utf-8");w.Write(stylesheet)};return
 case "/maps":
 default:http.NotFound(w,r);return
 }
 p:=Page{Filter:Filter{Latitude:55.75,Longitude:37.62,RadiusMeters:5000,Limit:50},Tiles:h.tiles,Attribution:h.attribution,OSM:!h.tiles,Cities:Cities,Categories:Categories,City:"moscow"};status:=200
 if provider,ok:=h.finder.(interface{Cities(context.Context)([]City,error)});ok{ctx,cancel:=context.WithTimeout(r.Context(),time.Second);if cities,e:=provider.Cities(ctx);e==nil&&len(cities)>0{p.Cities=cities};cancel()}
 findCity:=func(code string)(City,bool){for _,c:=range p.Cities{if c.Code==code||c.Name==code{return c,true}};return FindCity(code)}
 {
  v,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil{w.WriteHeader(400);return}
  // Search engine deep link: only q and optional known city. Coordinate
  // search remains the canonical form; no browser location is inferred.
  if !v.Has("lat")&&!v.Has("lon"){
   for k,values:=range v{if len(values)!=1||(k!="q"&&k!="city"&&k!="category"){w.WriteHeader(400);return}}
   city:=v.Get("city");if city==""{city="moscow"};c,ok:=findCity(city);if !ok{w.WriteHeader(400);return}
   p.City=c.Code
   // Normalize the short link to exactly the five canonical search fields.
   v.Del("city")
   v.Set("lat",strconv.FormatFloat(c.Lat,'f',6,64));v.Set("lon",strconv.FormatFloat(c.Lon,'f',6,64));v.Set("radius","20000")
   if !v.Has("q"){v.Set("q","")};if !v.Has("category"){v.Set("category","")}
   if v.Get("q")==""&&v.Get("category")==""{v.Set("radius","1000")}
  }else{p.City="";if v.Has("city"){if len(v["city"])!=1{w.WriteHeader(400);return};if c,ok:=findCity(v.Get("city"));ok{p.City=c.Code;v.Set("lat",strconv.FormatFloat(c.Lat,'f',6,64));v.Set("lon",strconv.FormatFloat(c.Lon,'f',6,64))}else if v.Get("city")!=""{w.WriteHeader(400);return};v.Del("city")}}
  if len(v)!=5{w.WriteHeader(400);return}
  for _,k:=range []string{"lat","lon","radius","q","category"}{if len(v[k])!=1{w.WriteHeader(400);return}}
  if len(v.Get("lat"))>20||len(v.Get("lon"))>20||len(v.Get("radius"))>5{w.WriteHeader(400);return}
  a,e1:=strconv.ParseFloat(v.Get("lat"),64);b,e2:=strconv.ParseFloat(v.Get("lon"),64);radius,e3:=strconv.Atoi(v.Get("radius"))
  p.Filter=Filter{Latitude:a,Longitude:b,RadiusMeters:radius,Query:strings.TrimSpace(v.Get("q")),Category:v.Get("category"),Limit:50};p.Searched=true
  if e1!=nil||e2!=nil||e3!=nil||!p.Filter.Valid()||math.Abs(a)>85{w.WriteHeader(400);return}
  select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.WriteHeader(429);return}
  ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second);defer cancel()
  p.Places,e=h.finder.Nearby(ctx,p.Filter)
  if e!=nil||len(p.Places)>50||ctx.Err()!=nil{status=503;p.Places=nil;p.Message="Карта временно недоступна."}else{
   seen:=map[int64]bool{}
   for _,x:=range p.Places{
    if x.ID<=0||seen[x.ID]||math.IsNaN(x.Latitude)||math.IsNaN(x.Longitude)||math.IsNaN(x.DistanceMeters)||math.Abs(x.Latitude)>90||math.Abs(x.Longitude)>180||x.DistanceMeters<0||x.DistanceMeters>float64(radius)+1{status=503;p.Places=nil;p.Message="Некорректные данные каталога.";break};seen[x.ID]=true
   }
   if status==200&&len(p.Places)==0{p.Message="По выбранным параметрам организации не найдены."}
  }
 }
 var b bytes.Buffer;if layout.Execute(&b,p)!=nil||b.Len()>1<<20{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(status);w.Write(b.Bytes())
}
