package crawlpolicy

import("net/http";"testing";"time")

func TestOriginBackoff(t *testing.T){
 now:=time.Date(2026,12,6,12,0,0,0,time.UTC)
 for _,tc:=range []struct{status int;robots bool;hint string;want time.Duration}{
  {200,false,"86400",0},{404,true,"86400",0},{403,false,"86400",0},{403,true,"",time.Hour},
  {429,false,"",15*time.Minute},{429,false,"2",15*time.Minute},{503,false,"3600",time.Hour},
  {503,true,"bad",15*time.Minute},{500,false,"-1",5*time.Minute},
  {503,false,now.Add(2*time.Hour).Format(http.TimeFormat),2*time.Hour},
  {503,false,now.Add(-time.Hour).Format(http.TimeFormat),5*time.Minute},
  {429,false,"184467440737095516150",MaxOriginBackoff},{503,false,"604801",MaxOriginBackoff},
 }{h:=make(http.Header);if tc.hint!=""{h.Set("Retry-After",tc.hint)};if got:=OriginBackoff(tc.status,tc.robots,h,now);got!=tc.want{t.Fatal(tc,got)}}
 h:=http.Header{"Retry-After":{"3600","7200"}};if got:=OriginBackoff(429,false,h,now);got!=15*time.Minute{t.Fatal(got)}
}
