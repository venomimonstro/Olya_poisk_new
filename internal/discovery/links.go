// Package discovery selects conservative same-origin candidates. It does
// not authorize network requests or grant indexing permission.
package discovery

import (
 "crypto/sha256"
 "net/url"
 "path"
 "sort"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const PerDocument=4
const MaxInput=256
type candidate struct{url string; score [32]byte}

func Select(source string,links []string)[]string{
 n,e:=registry.Normalize(source);if e!=nil||n!=source||len(links)>MaxInput{return nil}
 base,e:=url.Parse(n);if e!=nil{return nil}
 seen:=map[string]bool{}
 choices:=make([]candidate,0,len(links))
 for _,raw:=range links{
  v,e:=registry.Normalize(raw);if e!=nil||v==source||seen[v]{continue}
  u,e:=url.Parse(v);if e!=nil||u.Scheme!=base.Scheme||u.Host!=base.Host||!plausible(u){continue}
  seen[v]=true
  choices=append(choices,candidate{v,sha256.Sum256([]byte(source+"\x00"+v))})
 }
 sort.Slice(choices,func(i,j int)bool{return string(choices[i].score[:])<string(choices[j].score[:])})
 if len(choices)>PerDocument{choices=choices[:PerDocument]}
 out:=make([]string,0,len(choices));for _,c:=range choices{out=append(out,c.url)};return out
}
func plausible(u *url.URL)bool{
 // Conservative automatic expansion only. Explicit operator seeds may
 // retain useful query parameters; this path avoids automatic facet traps.
 if u.RawQuery!=""||u.ForceQuery||len(u.EscapedPath())>512||strings.Count(u.Path,"/")>6{return false}
 p:=strings.ToLower(u.Path)
 if trapPath(u,p){return false}
 if p=="/robots.txt"||strings.HasPrefix(p,"/.well-known/"){return false}
 for _,segment:=range strings.Split(strings.Trim(p,"/"),"/"){
  switch segment{case "admin","wp-admin","wp-login.php","login","logout","register","cart","checkout","account","search","calendar","api","wp-json","xmlrpc.php","wp-content","wp-includes","ajax","auth","oauth","session","captcha","rss","feed","feeds","compare","wishlist","subscribe","unsubscribe","print","rss.xml","robots.txt","sitemap.xml":return false}
 }
 switch path.Ext(p){case ".jpg",".jpeg",".png",".gif",".webp",".svg",".ico",".css",".js",".zip",".gz",".tar",".pdf",".mp4",".mp3",".woff",".woff2",".xml",".exe",".json",".csv",".txt",".rss",".atom",".map",".webmanifest",".ttf",".otf",".eot",".avif",".bmp",".tiff",".webm",".avi",".mov",".wav",".ogg",".rar",".7z",".apk",".doc",".docx",".xls",".xlsx",".ppt",".pptx",".sql",".bak",".log":return false}
 return true
}

// PageCandidate shares the same conservative automatic discovery policy with
// sitemap sampling. It never authorizes a fetch.
func PageCandidate(source,raw string)string{
 n,e:=registry.Normalize(raw);if e!=nil||n==source{return ""}
 base,e:=url.Parse(source);if e!=nil{return ""};u,e:=url.Parse(n)
 if e!=nil||u.Scheme!=base.Scheme||u.Host!=base.Host||!plausible(u){return ""};return n
}
