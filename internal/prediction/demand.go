package prediction
import("encoding/json";"errors";"io";"strings";"time";"net/url";"github.com/venomimonstro/Olya_poisk_new/internal/registry")
type demandKey struct{Origin,Kind string}
type demandHint struct{Origin string `json:"origin"`;Kind string `json:"kind"`;Weight int `json:"weight"`;Expires time.Time `json:"expires_at"`}
type Demand struct{items map[demandKey]demandHint}
// Only reviewed aggregates, no user IDs, query text or user-supplied priorities.
// Expiration is checked again on use. Demand cannot grant crawl permission.
func ParseDemand(raw string,now time.Time)(*Demand,error){
 if len(raw)>256<<10||now.IsZero(){return nil,errors.New("invalid demand input")}
 d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields()
 var hints []demandHint;var extra any
 if d.Decode(&hints)!=nil||d.Decode(&extra)!=io.EOF||hints==nil||len(hints)>1000{return nil,errors.New("invalid demand list")}
 out:=&Demand{items:map[demandKey]demandHint{}}
 for _,h:=range hints{
  n,e:=registry.Normalize(h.Origin+"/");u,ue:=url.Parse(n)
  if e!=nil||ue!=nil||u.Scheme+"://"+u.Host!=h.Origin||u.Path!="/"||u.RawQuery!=""||!Class(h.Kind)||h.Weight<1||h.Weight>100||!h.Expires.After(now)||h.Expires.After(now.Add(7*Day)){return nil,errors.New("invalid demand hint")}
  k:=demandKey{h.Origin,h.Kind};if _,ok:=out.items[k];ok{return nil,errors.New("duplicate demand hint")};out.items[k]=h
 }
 return out,nil
}
func(d *Demand) Weight(origin,kind string,now time.Time)int{
 if d==nil{return 0};h,ok:=d.items[demandKey{origin,kind}];if !ok||!h.Expires.After(now){return 0};return h.Weight
}
