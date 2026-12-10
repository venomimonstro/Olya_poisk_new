package search
import "context"
var regions=[]string{"Россия","Москва","Санкт-Петербург","Казань","Екатеринбург","Новосибирск","Краснодар","Самара","Ростов-на-Дону","Волгоград","Нижний Новгород","Уфа","Пермь","Челябинск","Воронеж"}
func Regions()[]string{return append([]string(nil),regions...)}
func ValidRegion(v string)bool{if v==""{return true};for _,r:=range regions{if v==r{return true}};return false}
type regionKey struct{}
func WithRegion(ctx context.Context,v string)context.Context{if !ValidRegion(v){v=""};return context.WithValue(ctx,regionKey{},v)}
func selectedRegion(ctx context.Context)string{v,_:=ctx.Value(regionKey{}).(string);return v}
func regionalBoost(ctx context.Context,p Plan,v Presentation)float64{
 region:=selectedRegion(ctx)
 if region==""||region=="Россия"||queryRegion(p)!=""{return 1}
 if v.Region==region{return 1.5}
 return 1
}
