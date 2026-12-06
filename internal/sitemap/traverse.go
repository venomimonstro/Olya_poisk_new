package sitemap

import (
 "bytes"
 "context"
 "crypto/sha256"
 "errors"
 "net/url"
 "sort"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxDepth=3
const MaxChildren=4
const MaxPages=12
const MaxMapsPerOrigin=16

type Traversal struct{Maps,Pages []string;Entries int;Partial bool}
func exactOrigin(raw string)(string,error){
 n,e:=registry.Normalize(raw);if e!=nil||n!=raw{return "",errors.New("invalid sitemap source")}
 u,e:=url.Parse(n);if e!=nil{return "",e};return u.Scheme+"://"+u.Host,nil
}
func mapCandidate(origin,source,raw string)string{
 n,e:=registry.Normalize(raw);if e!=nil||n==source{return ""}
 u,e:=url.Parse(n);if e!=nil||u.Scheme+"://"+u.Host!=origin||u.RawQuery!=""||u.ForceQuery||len(u.EscapedPath())>512||strings.Count(u.Path,"/")>6{return ""}
 if !strings.HasSuffix(strings.ToLower(u.Path),".xml"){return ""}
 return n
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
 origin,e:=exactOrigin(source);if e!=nil||len(raw)>64{return nil}
 var out []string
 for _,v:=range raw{out=addMap(out,mapCandidate(origin,source,v))};return out
}
// Plan validates the complete response before returning any candidates. Each
// map contributes at most four children or twelve sampled pages. No network
// request is performed here; all candidates require separate durable leases.
func Plan(ctx context.Context,source string,depth int,body []byte)(Traversal,error){
 var out Traversal
 origin,e:=exactOrigin(source);if e!=nil||depth<1||depth>MaxDepth||len(body)==0||len(body)>fetch.MaxSitemap{return out,errors.New("invalid sitemap observation")}
 sampler,e:=NewSampler(origin,16,2);if e!=nil{return out,e}
 report,e:=Parse(bytes.NewReader(body),func(entry Entry)error{
  if e:=ctx.Err();e!=nil{return e}
  if entry.Index{
   if depth==MaxDepth{out.Partial=true;return nil}
   n:=mapCandidate(origin,source,entry.Location);if n==""{out.Partial=true;return nil};out.Maps=addMap(out.Maps,n);return nil
  }
  n:=discovery.PageCandidate(source,entry.Location);if n==""{out.Partial=true;return nil};entry.Location=n;return sampler.Add(entry)
 });if e!=nil{return Traversal{},e}
 groups,_:=sampler.Groups()
 for round:=0;round<2;round++{for _,g:=range groups{if round<len(g.Entries)&&len(out.Pages)<MaxPages{out.Pages=append(out.Pages,g.Entries[round].Location)}}}
 out.Entries=report.Entries;out.Partial=out.Partial||report.Entries>len(out.Maps)+len(out.Pages)
 return out,nil
}
