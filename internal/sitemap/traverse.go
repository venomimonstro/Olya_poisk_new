package sitemap

import (
 "bytes"
 "context"
 "crypto/sha256"
 "errors"
 "net/url"
 "sort"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxDepth=3
const MaxChildren=4
const MaxPages=48
const sitemapSamplePerGroup=16
const MaxMapsPerOrigin=64
const progressivePerGroup=32

type Traversal struct{Maps,Pages []string;Entries int;Partial,More bool; ProductFeed bool; Offers []ProductOffer}
func exactOrigin(raw string)(string,error){
 n,e:=registry.Normalize(raw);if e!=nil||n!=raw{return "",errors.New("invalid sitemap source")}
 u,e:=url.Parse(n);if e!=nil{return "",e};return u.Scheme+"://"+u.Host,nil
}
func addMap(maps []string,n string)[]string{
 if n==""{return maps}
 for _,v:=range maps{if v==n{return maps}}
 maps=append(maps,n)
 sort.Slice(maps,func(i,j int)bool{a,b:=sha256.Sum256([]byte(maps[i])),sha256.Sum256([]byte(maps[j]));return bytes.Compare(a[:],b[:])<0})
 if len(maps)>MaxChildren{maps=maps[:MaxChildren]};return maps
}
// Roots accepts only exact-origin XML URLs advertised by robots.txt.
func Roots(source string,raw []string)[]string{
 var out []string
 for _,v:=range RootCandidates(source,raw){out=addMap(out,v)};return out
}
// RootCandidates validates the bounded robots list before the caller removes
// known maps. Roots still imposes the four-at-a-time admission limit.
func RootCandidates(source string,raw []string)[]string{
 origin,e:=exactOrigin(source);if e!=nil||len(raw)>64{return nil}
 var out []string;seen:=map[string]bool{}
 for _,v:=range raw{n:=mapCandidate(origin,source,v);if n!=""&&!seen[n]{seen[n]=true;out=append(out,n)}}
 return out
}
// Plan validates the complete response before returning any candidates. Each
// map contributes at most four children or forty-eight sampled pages. No network
// request is performed here; all candidates require separate durable leases.
func Plan(ctx context.Context,source string,depth int,body []byte)(Traversal,error){
 return PlanAt(ctx,source,depth,body,time.Now())
}

// PlanAt rotates deterministic discovery once per UTC seven-day epoch.
// lastmod is an untrusted hint for at most one of the bounded page slots;
// it never changes a known job's refresh deadline or confirms freshness.
func PlanAt(ctx context.Context,source string,depth int,body []byte,now time.Time)(Traversal,error){
 return planAt(ctx,source,depth,body,now,nil)
}

// PlanProgressive excludes exact known URL hashes before sampling. A full
// valid response is still required. More counts only eligible unseen entries.
func PlanProgressive(ctx context.Context,source string,depth int,body []byte,now time.Time,known func(string)bool)(Traversal,error){
 if known==nil{return Traversal{},errors.New("missing exact membership")}
 return planAt(ctx,source,depth,body,now,known)
}
func planAt(ctx context.Context,source string,depth int,body []byte,now time.Time,known func(string)bool)(Traversal,error){
 var out Traversal
 origin,e:=exactOrigin(source);if e!=nil||depth<1||depth>MaxDepth||len(body)==0||len(body)>fetch.MaxSitemap||now.Unix()<0{return out,errors.New("invalid sitemap observation")}
 if yes,err:=isYML(body);err!=nil{return out,err}else if yes{return planYML(ctx,source,body,now)}
 epoch:=uint64(now.Unix()/604800)
 perGroup:=sitemapSamplePerGroup
 if known!=nil{perGroup=progressivePerGroup}
 sampler,e:=NewRotatingSampler(origin,24,perGroup,epoch);if e!=nil{return out,e}
 var recent Entry;var recentAt time.Time
 unseen:=0

 report,e:=parseDiscovery(body,func(entry Entry)error{
  if e:=ctx.Err();e!=nil{return e}
  if entry.Index{
   if depth==MaxDepth{out.Partial=true;return nil}
   n:=mapCandidate(origin,source,entry.Location);if n==""{out.Partial=true;return nil};if known!=nil&&known(n){return nil};unseen++;out.Maps=addRotatingMap(out.Maps,n,epoch);return nil
  }
  n:=discovery.PageCandidate(source,entry.Location);if n==""{out.Partial=true;return nil};if known!=nil&&known(n){return nil};unseen++;entry.Location=n
  u,_:=url.Parse(n)
  if date,ok:=recentLastmod(entry.LastModified,now);ok&&discovery.ContentPriority(u)>=0&&(recentAt.IsZero()||date.After(recentAt)||date.Equal(recentAt)&&groupLess(epoch,entry.Location,recent.Location)){recent, recentAt=entry,date}
  return sampler.Add(entry)
 });if e!=nil{return Traversal{},e}
 groups,_:=sampler.Groups()
 // Keep the rotating strata, but admit useful content before service routes.
 var choices []string
 for round:=0;round<perGroup;round++{for _,g:=range groups{if round<len(g.Entries){choices=append(choices,g.Entries[round].Location)}}}
 priority:=func(raw string)int{u,e:=url.Parse(raw);if e!=nil{return 0};return discovery.ContentPriority(u)}
 sort.SliceStable(choices,func(i,j int)bool{return priority(choices[i])>priority(choices[j])})
 if len(choices)>MaxPages{explore:=choices[MaxPages-1:];sort.SliceStable(explore,func(i,j int)bool{return groupLess(epoch,explore[i],explore[j])});choices=choices[:MaxPages]}
 out.Pages=choices
 if recent.Location!=""{
  found:=false;for _,v:=range out.Pages{if v==recent.Location{found=true;break}}
  if !found{if len(out.Pages)==MaxPages{out.Pages=out.Pages[:MaxPages-1]};out.Pages=append(out.Pages,recent.Location)}
 }
 out.Entries=report.Entries
 if known!=nil{out.More=unseen>len(out.Maps)+len(out.Pages);out.Partial=out.Partial||report.Partial||out.More}else{out.Partial=out.Partial||report.Partial||report.Entries>len(out.Maps)+len(out.Pages)}
 return out,nil
}

func addRotatingMap(maps []string,n string,epoch uint64)[]string{
 if n==""{return maps};for _,v:=range maps{if v==n{return maps}}
 maps=append(maps,n);sort.Slice(maps,func(i,j int)bool{return groupLess(epoch,maps[i],maps[j])})
 if len(maps)>MaxChildren{maps=maps[:MaxChildren]};return maps
}
func recentLastmod(raw string,now time.Time)(time.Time,bool){
 if len(raw)>40||raw==""{return time.Time{},false}
 date,e:=time.Parse(time.RFC3339,raw);if e!=nil{date,e=time.Parse("2006-01-02",raw)}
 if e!=nil||date.After(now)||date.Before(now.Add(-14*24*time.Hour)){return time.Time{},false};return date,true
}
