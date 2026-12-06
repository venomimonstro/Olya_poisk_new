package crawlpolicy

import (
 "net/http"
 "strconv"
 "strings"
 "time"
)

const MaxOriginBackoff=7*24*time.Hour

// OriginBackoff is a bounded scheduling hint, never indexing evidence.
// Malformed, ambiguous, past or short Retry-After values cannot reduce
// the conservative default. Large values are capped at seven days.
func OriginBackoff(status int,robots bool,h http.Header,now time.Time)time.Duration{
 var delay time.Duration
 switch{
 case status==429:delay=15*time.Minute
 case status>=500&&status<=599:delay=5*time.Minute
 case robots&&RobotsHTTP(status)==RobotsPause:delay=time.Hour
 default:return 0
 }
 if robots&&delay<15*time.Minute{delay=15*time.Minute}
 values:=h.Values("Retry-After");if len(values)!=1{return delay}
 raw:=strings.TrimSpace(values[0]);if raw==""||len(raw)>128{return delay}
 digits:=true;for _,c:=range raw{if c<'0'||c>'9'{digits=false;break}}
 var hinted time.Duration
 if digits{
  n,e:=strconv.ParseUint(raw,10,64)
  if e!=nil||n>=uint64(MaxOriginBackoff/time.Second){hinted=MaxOriginBackoff}else{hinted=time.Duration(n)*time.Second}
 }else if date,e:=http.ParseTime(raw);e==nil{
  hinted=date.Sub(now);if hinted>MaxOriginBackoff{hinted=MaxOriginBackoff}
 }
 if hinted>delay{return hinted};return delay
}
