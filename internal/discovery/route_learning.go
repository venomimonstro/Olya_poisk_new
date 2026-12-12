package discovery

import (
 "net/url"
 "sort"
 "strings"
 "unicode"
)

// RouteObservation is one current document, not one HTTP attempt.
// Exact hashes detect repeated content within the same route. Shortness
// alone is not a negative signal (e.g. useful small product pages).
type RouteObservation struct { URL, Hash string; Profiled bool; Flags int; Rejected bool }
type routeCount struct { total,bad int; hashes map[string]bool }
type RouteHints map[string]int

// Group only stable first path components with a child path. Numeric
// IDs, root pages, single slugs and contacts must not poison a group.
func RouteKey(raw string)string{
 u,e:=url.Parse(raw);if e!=nil||isContactRoute(u.Path){return ""}
 parts:=strings.Split(strings.Trim(u.Path,"/"),"/")
 if len(parts)<2||len(parts[0])<2||len(parts[0])>64{return ""}
 for _,r:=range parts[0]{if !unicode.IsLetter(r)&&r!='-'&&r!='_'{return ""}}
 return strings.ToLower(parts[0])
}
func LearnRoutes(obs []RouteObservation)RouteHints{
 out:=RouteHints{};if len(obs)>80{return out}
 stats:=map[string]*routeCount{};seen:=map[string]bool{}
 for _,o:=range obs{
  k:=RouteKey(o.URL);if k==""||seen[o.URL]||(!o.Rejected&&(!o.Profiled||len(o.Hash)!=64)){continue}
  seen[o.URL]=true
  c:=stats[k];if c==nil{c=&routeCount{hashes:map[string]bool{}};stats[k]=c}
  c.total++
  if o.Rejected||c.hashes[o.Hash]||o.Flags&(2|16)!=0{c.bad++}
  if !o.Rejected{c.hashes[o.Hash]=true}
 }
 for k,c:=range stats{
  if c.total<6{continue}
  if c.total>=10&&c.bad*100>=c.total*90{out[k]=-12}else if c.bad*100>=c.total*60{out[k]=-8}else if c.total>=8&&c.bad*100<=c.total*15{out[k]=3}
 }
 return out
}
func(h RouteHints)Adjustment(raw string)int{return h[RouteKey(raw)]}
func(h RouteHints)Priority(raw string)int{
 p:=QueuePriority(raw)+h.Adjustment(raw)*10
 if p<20{return 20};if p>240{return 240};return p
}
// Reorder sitemap samples stably: preserve one last-position exploration
// candidate and original order for equal learned priority. No URL is deleted.
func(h RouteHints)Order(urls []string)[]string{
 if len(h)==0||len(urls)<3{return urls}
 out:=append([]string(nil),urls...)
 sort.SliceStable(out[:len(out)-1],func(i,j int)bool{return h.Adjustment(out[i])>h.Adjustment(out[j])})
 return out
}

// Limit automatic amplification only after strong same-origin evidence.
// Keep one sample per heavily polluted route in each discovery batch,
// never ban the host, explicit seeds, or existing queued URLs.
func(h RouteHints) LimitNoise(urls []string)[]string{
 if len(h)==0{return urls}
 seen:=map[string]bool{};out:=make([]string,0,len(urls))
 for _,u:=range urls{k:=RouteKey(u);if k!=""&&h[k]<=-12{if seen[k]{continue};seen[k]=true};out=append(out,u)}
 return out
}
