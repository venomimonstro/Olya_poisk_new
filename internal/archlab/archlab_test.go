package archlab

import (
 "crypto/sha256"
 "fmt"
 "math"
 "net/http"
 "testing"
 "time"
)

func TestLastModifiedHint(t *testing.T) {
 now:=time.Date(2026,12,8,0,0,0,0,time.UTC)
 baseline:=http.Header{"Date":{now.Format(http.TimeFormat)},"Last-Modified":{now.Add(-day).Format(http.TimeFormat)}}
 if got,ok:=LastModifiedHint(baseline,now);!ok||!got.Equal(now.Add(-day)){t.Fatal(got,ok)}
 for _,tc:=range []struct{key string;values []string}{{"Vary",[]string{"Cookie"}},{"Cache-Control",[]string{"public, no-store"}},{"Date",nil},{"Date",[]string{now.Add(time.Second).Format(http.TimeFormat)}},{"Last-Modified",[]string{now.Add(time.Second).Format(http.TimeFormat)}},{"Last-Modified",[]string{"bad"}},{"Last-Modified",[]string{"a","b"}}}{
  t.Run(tc.key+fmt.Sprint(tc.values),func(t *testing.T){h:=baseline.Clone();h[tc.key]=tc.values;if _,ok:=LastModifiedHint(h,now);ok{t.Fatal("accepted unsafe hint")}})
 }
}

func TestChangeProfile(t *testing.T){
 var stable,active ChangeProfile
 if r,e:=stable.Recommend(30*day);e!=nil||r!=30*day{t.Fatal(r,e)}
 for i:=0;i<64;i++{var e error;stable,e=stable.Observe(day,false);if e!=nil{t.Fatal(e)};active,e=active.Observe(day,true);if e!=nil{t.Fatal(e)}}
 s,e:=stable.Recommend(30*day);if e!=nil||s!=60*day{t.Fatal(s,e)}
 a,e:=active.Recommend(30*day);if e!=nil||a!=15*day{t.Fatal(a,e)}
 if _,e=stable.Observe(time.Second,true);e==nil{t.Fatal("bad interval")}
 if _,e=(ChangeProfile{Samples:1,DailyHazard:math.NaN()}).Recommend(day);e==nil{t.Fatal("NaN")}
}

func TestURLBloom(t *testing.T){
 const n=10000
 b,e:=NewURLBloom(n);if e!=nil{t.Fatal(e)}
 for i:=0;i<n;i++{if e=b.Add(sha256.Sum256([]byte(fmt.Sprint(i))));e!=nil{t.Fatal(e)}}
 falsePositive:=0
 for i:=0;i<n;i++{if !b.MayContain(sha256.Sum256([]byte(fmt.Sprint(i)))){t.Fatal("false negative")};if b.MayContain(sha256.Sum256([]byte(fmt.Sprint(i+n)))){falsePositive++}}
 t.Logf("items=%d allocated_bytes=%d false_positive=%d/%d",n,b.AllocatedBytes(),falsePositive,n)
 if falsePositive>200{t.Fatal("unexpected fixture false positive rate",falsePositive)}
 if b.Add([32]byte{})==nil{t.Fatal("over capacity")}
 if _,e=NewURLBloom(20_000_001);e==nil{t.Fatal("over budget")}
}
