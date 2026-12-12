package mapsimport
import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "math"
 "net"
 "net/mail"
 "net/url"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
 "github.com/venomimonstro/Olya_poisk_new/internal/maps"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)
var ErrRow=errors.New("invalid or incomplete 2GIS record")
type Row struct{
 Organization string `json:"organization_id"`
 Branch string `json:"branch_id"`
 Name string `json:"name"`
 Website string `json:"website"`
 Host string `json:"host"`
 Category string `json:"category"`
 CategoryLabel string `json:"category_label"`
 Region string `json:"region"`
 Address string `json:"address"`
 Phone string `json:"phone"`
 Email string `json:"email"`
 Hours string `json:"hours"`
 Description string `json:"description"`
 Latitude float64 `json:"latitude"`
 Longitude float64 `json:"longitude"`
 ObservedAt time.Time `json:"observed_at"`
}
type Item struct{
 ID string `json:"id"`
 Type string `json:"type"`
 Name string `json:"name"`
 CityAlias string `json:"city_alias"`
 RegionID json.RawMessage `json:"region_id"`
 Deleted bool `json:"is_deleted"`
 Address string `json:"address_name"`
 AddressComment string `json:"address_comment"`
 Description string `json:"description"`
 Org *struct{ID string `json:"id"`} `json:"org"`
 Point *struct{Lat *float64 `json:"lat"`;Lon *float64 `json:"lon"`} `json:"point"`
 Rubrics []struct{Name string `json:"name"`} `json:"rubrics"`
 Groups []struct{Contacts []struct{Type,Value,Text,URL string} `json:"contacts"`} `json:"contact_groups"`
 Schedule json.RawMessage `json:"schedule"`
}
func clean(s string,n int)string{
 s=strings.Join(strings.Fields(strings.Map(func(r rune)rune{if unicode.IsControl(r)||unicode.Is(unicode.Cf,r){return ' '};return r},s))," ")
 if len(s)<=n{return s};s=s[:n];for !utf8.ValidString(s){s=s[:len(s)-1]};return strings.TrimSpace(s)
}
func stable(s string)string{h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:])}
func website(s string)(string,string){
 s=strings.TrimSpace(s);if s==""{return "",""};if !strings.Contains(s,"://"){s="https://"+s}
 u,e:=url.Parse(s);if e!=nil||u.User!=nil||u.Port()!=""{return "",""}
 u.RawQuery="";u.ForceQuery=false;u.Fragment=""
 n,e:=registry.Normalize(u.String());if e!=nil{return "",""};u,e=url.Parse(n);if e!=nil{return "",""}
 h:=u.Hostname();if net.ParseIP(h)!=nil||!strings.Contains(h,"."){return "",""}
 for _,tail:=range []string{".local",".internal",".localhost",".onion",".test",".invalid"}{if strings.HasSuffix(h,tail){return "",""}}
 // Do not assign a social network or directory the city of a customer.
 for _,domain:=range []string{"2gis.ru","2gis.com","vk.com","t.me","ok.ru","instagram.com","facebook.com","wa.me","yandex.ru","google.com","youtube.com","dzen.ru","taplink.cc","linktr.ee"}{if h==domain||strings.HasSuffix(h,"."+domain){return "",""}}
 return n,h
}
func classify(s string)string{
 s=strings.ToLower(s)
 for _,r:=range []struct{code string;words []string}{
 {"food",[]string{"кафе","ресторан","кофейн","столов","пицц","бар","пекар"}},
 {"auto",[]string{"авто","шиномонтаж","мотосервис"}},
 {"health",[]string{"клиник","медицин","стоматолог","аптек","больниц"}},
 {"beauty",[]string{"красот","парикмахер","маникюр","космет"}},
 {"education",[]string{"школ","образован","университет","детский сад"}},
 {"sport",[]string{"спорт","фитнес","бассейн"}},
 {"hotel",[]string{"отел","гостиниц","хостел"}},
 {"finance",[]string{"банк","страхован","финанс"}},
 {"shop",[]string{"магазин","торгов","супермаркет"}},
 {"service",[]string{"ремонт","услуг","сервис","ателье"}},
 {"office",[]string{"офис","агентств"}},
 }{for _,w:=range r.words{if strings.Contains(s,w){return r.code}}};return "other"
}
func schedule(raw json.RawMessage)string{
 var days map[string]struct{WorkingHours []struct{From,To string} `json:"working_hours"`;Breaks []struct{From,To string} `json:"breaks"`}
 if json.Unmarshal(raw,&days)!=nil{return ""}
 var out []string
 for _,d:=range []struct{k,n string}{{"Mon","Пн"},{"Tue","Вт"},{"Wed","Ср"},{"Thu","Чт"},{"Fri","Пт"},{"Sat","Сб"},{"Sun","Вс"}}{v,ok:=days[d.k];if !ok{v,ok=days[strings.ToLower(d.k)]};if !ok{continue};var spans []string;for _,h:=range v.WorkingHours{if h.From!=""&&h.To!=""{spans=append(spans,h.From+"–"+h.To)}};if len(spans)>0{out=append(out,d.n+" "+strings.Join(spans,", "))}}
 return clean(strings.Join(out,"; "),512)
}
func Parse(raw json.RawMessage,city maps.City,category string,now time.Time)(Row,error){
 var it Item;if json.Unmarshal(raw,&it)!=nil||it.Deleted||it.ID==""||len(it.ID)>256||it.Type!="branch"&&it.Type!="firm"||it.Point==nil||it.Point.Lat==nil||it.Point.Lon==nil||!maps.ValidCategory(category){return Row{},ErrRow}
 a,b:=*it.Point.Lat,*it.Point.Lon
 if math.IsNaN(a)||math.IsNaN(b)||math.Abs(a)>85||math.Abs(b)>180||a==0&&b==0{return Row{},ErrRow}
 // A region project can include satellite cities. Never assign distant
 // points to the selected metropolitan area.
 dlat:=radians(a-city.Lat);dlon:=radians(b-city.Lon);x:=math.Pow(math.Sin(dlat/2),2)+math.Cos(radians(a))*math.Cos(radians(city.Lat))*math.Pow(math.Sin(dlon/2),2)
 if 12742*math.Asin(math.Sqrt(math.Min(1,x)))>80{return Row{},ErrRow}
 org:=it.ID;if it.Org!=nil&&it.Org.ID!=""{org=it.Org.ID}
 // Source-scoped branch identity. Keep branch-specific name and website
 // instead of assigning one franchisee's contacts to every branch.
 _=org
 r:=Row{Organization:stable("2gis-branch:"+it.ID),Branch:stable("2gis-branch:"+it.ID),Name:clean(it.Name,320),Region:city.Code,Address:clean(strings.TrimSpace(it.Address+" "+it.AddressComment),512),Latitude:a,Longitude:b,ObservedAt:now.UTC(),Description:clean(it.Description,2000),Hours:schedule(it.Schedule)}
 if r.Name==""{return Row{},ErrRow}
 labels:=[]string{};for _,v:=range it.Rubrics{if s:=clean(v.Name,160);s!=""{labels=append(labels,s)}}
 r.CategoryLabel=clean(strings.Join(labels,", "),320);r.Category=classify(r.CategoryLabel+" "+r.Name);if category!=""&&r.Category!=category{return Row{},ErrRow}
 seen:=map[string]bool{};var phones []string
 for _,g:=range it.Groups{for _,c:=range g.Contacts{switch c.Type{
 case "phone":v:=clean(c.Value,80);digits:=0;for _,x:=range v{if x>='0'&&x<='9'{digits++}};if digits>=7&&!seen[v]&&len(phones)<4{phones=append(phones,v);seen[v]=true}
 case "email":v:=clean(strings.TrimPrefix(c.Value,"mailto:"),254);if r.Email==""{if m,e:=mail.ParseAddress(v);e==nil&&m.Address==v{r.Email=v}}
 case "website":if r.Website==""{r.Website,r.Host=website(c.Value);if r.Website==""{r.Website,r.Host=website(c.URL)}}
 }}}
 r.Phone=clean(strings.Join(phones,"; "),320);return r,nil
}
func radians(x float64)float64{return x*math.Pi/180}
