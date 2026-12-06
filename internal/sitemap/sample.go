package sitemap

import (
 "crypto/sha256"
 "encoding/binary"
 "errors"
 "net/url"
 "sort"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

type sample struct{ entry Entry; score uint64 }
type bucket struct{ count int; items []sample }
type Sampler struct{
 origin string
 groups map[string]*bucket
 maxGroups,perGroup int
 rejected int
 epoch *uint64
}
type Group struct{ Pattern string; Observations int; Entries []Entry }

// NewSampler deliberately accepts only the sitemap's own origin. Cross-origin
// sitemap delegation must be handled by a separate verified source policy.
func NewSampler(origin string,groups,perGroup int)(*Sampler,error){
 n,e:=registry.Normalize(origin);if e!=nil{return nil,e}
 u,e:=url.Parse(n);if e!=nil||u.Path!="/"||u.RawQuery!=""||u.ForceQuery{return nil,errors.New("expected origin")}
 if groups<2||groups>128||perGroup<1||perGroup>32{return nil,errors.New("invalid sample limits")}
 return &Sampler{origin:u.Scheme+"://"+u.Host,groups:make(map[string]*bucket),maxGroups:groups,perGroup:perGroup},nil
}

// NewRotatingSampler retains the lowest ranked strata and URLs for an
// explicit epoch. A later epoch explores different strata without retaining
// the entire sitemap. The retained subset is independent of input order.
func NewRotatingSampler(origin string,groups,perGroup int,epoch uint64)(*Sampler,error){
 s,e:=NewSampler(origin,groups,perGroup);if e!=nil{return nil,e};s.epoch=&epoch;return s,nil
}
func rotationScore(epoch uint64,kind byte,value string)[32]byte{
 var prefix [9]byte;binary.BigEndian.PutUint64(prefix[:8],epoch);prefix[8]=kind
 h:=sha256.New();h.Write(prefix[:]);h.Write([]byte(value));var out [32]byte;copy(out[:],h.Sum(nil));return out
}
func groupLess(epoch uint64,a,b string)bool{
 x,y:=rotationScore(epoch,1,a),rotationScore(epoch,1,b)
 return string(x[:])<string(y[:])||x==y&&a<b
}
func pattern(u *url.URL)string{
 p:=strings.Split(strings.Trim(u.EscapedPath(),"/"),"/")
 if len(p)==1&&p[0]==""{return "/"}
 if len(p)>4{p=p[:4]}
 for i,s:=range p{
  numeric:=s!=""
  for _,c:=range s{if c<'0'||c>'9'{numeric=false;break}}
  if numeric{p[i]="{id}"}else if i>=1{p[i]="{segment}"}
 }
 k:="/"+strings.Join(p,"/")
 if u.RawQuery!=""||u.ForceQuery{k+="?{query}"}
 if len(k)>256{return "{overflow}"}
 return k
}

// Add retains bottom-k deterministic hashes within bounded strata. Counts are
// observations, not distinct URL counts. It never schedules a network request.
func(s *Sampler) Add(e Entry)error{
 if e.Index{return errors.New("sitemap index needs separate traversal")}
 n,err:=registry.Normalize(e.Location)
 if err!=nil{s.rejected++;return nil}
 u,err:=url.Parse(n);if err!=nil||u.Scheme+"://"+u.Host!=s.origin{s.rejected++;return nil}
 e.Location=n
 key:=pattern(u)
 b:=s.groups[key]
 if b==nil{
  if s.epoch!=nil{
   if len(s.groups)>=s.maxGroups{
    worst:="";for k:=range s.groups{if worst==""||groupLess(*s.epoch,worst,k){worst=k}}
    if !groupLess(*s.epoch,key,worst){return nil};delete(s.groups,worst)
   }
   b=&bucket{};s.groups[key]=b
  }else if len(s.groups)>=s.maxGroups-1{key="{overflow}";b=s.groups[key]}
  if b==nil{b=&bucket{};s.groups[key]=b}
 }
 b.count++
 for _,x:=range b.items{if x.entry.Location==n{return nil}}
 sum:=sha256.Sum256([]byte(n));if s.epoch!=nil{sum=rotationScore(*s.epoch,2,n)}
 v:=sample{e,binary.BigEndian.Uint64(sum[:8])}
 if len(b.items)<s.perGroup{b.items=append(b.items,v);return nil}
 worst:=0
 for i:=1;i<len(b.items);i++{if less(b.items[worst],b.items[i]){worst=i}}
 if less(v,b.items[worst]){b.items[worst]=v}
 return nil
}
func less(a,b sample)bool{return a.score<b.score||a.score==b.score&&a.entry.Location<b.entry.Location}
func(s *Sampler) Groups()([]Group,int){
 out:=make([]Group,0,len(s.groups))
 for k,b:=range s.groups{
  xs:=append([]sample(nil),b.items...);sort.Slice(xs,func(i,j int)bool{return less(xs[i],xs[j])})
  g:=Group{Pattern:k,Observations:b.count}
  for _,x:=range xs{g.Entries=append(g.Entries,x.entry)}
  out=append(out,g)
 }
 sort.Slice(out,func(i,j int)bool{if s.epoch!=nil{return groupLess(*s.epoch,out[i].Pattern,out[j].Pattern)};return out[i].Pattern<out[j].Pattern})
 return out,s.rejected
}
