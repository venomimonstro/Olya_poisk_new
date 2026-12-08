package crawlpolicy

import (
 "strconv"
 "strings"
 "time"
)
const MaxCrawlDelay=5*time.Minute
// Crawl-delay is a voluntary extension, not an RFC 9309 rule. Round up
// to whole seconds; reject unreasonably long or malformed selected values
// rather than silently crawl faster than the requested pace.
func parseCrawlDelay(s string)(time.Duration,bool){
 if s==""||len(s)>16{return 0,false}
 a,b,decimal:=strings.Cut(s,".")
 if a==""||decimal&&(b==""||len(b)>6){return 0,false}
 for _,c:=range a+b{if c<'0'||c>'9'{return 0,false}}
 n,e:=strconv.ParseUint(a,10,32);if e!=nil{return 0,false}
 if strings.Trim(b,"0")!=""{n++}
 if n>uint64(MaxCrawlDelay/time.Second){return 0,false}
 return time.Duration(n)*time.Second,true
}
