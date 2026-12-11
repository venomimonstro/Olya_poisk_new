package search
import("context";"testing";"time")
func TestBMWAliasPlan(t *testing.T){
 for _,v:=range []struct{raw,want string}{
 {"BMW","bmw OR бмв"},{"бмв","bmw OR бмв"},{"bwm","bmw OR бмв"},{"иьц","bmw OR бмв"},{"бмв х5","bmw x5 OR бмв x5"},
 {"bmw x6","bmw x6 OR бмв x6"},{"bmw ремонт",""},{"site:example.org bmw",""},{"\"бмв\"",""},
 }{if got:=bmwAliasPlan(v.raw,nil);got!=v.want{t.Fatal(v,got)}}
 for _,q:=range []string{"bmw","бмв","bwm","иьц"}{
  got,e:=searchWebQuery(context.Background(),q,func(_ context.Context,v string)([]Hit,error){
   if v=="bmw OR бмв"{return []Hit{{Title:"БМВ",URL:"https://example.org/"}},nil};return nil,nil
  },nil)
  if e!=nil||len(got.Hits)!=1{t.Fatal(q,got,e)}
 }
}
func TestFreshnessMultiplier(t *testing.T){
 now:=time.Now()
 for _,v:=range []struct{t time.Time;want float64}{{now.Add(-time.Hour),1.04},{now.Add(-15*24*time.Hour),1.02},{now.Add(-31*24*time.Hour),1},{time.Time{},1},{now.Add(time.Hour),1}}{
 if got:=freshnessMultiplier(v.t,now);got!=v.want{t.Fatal(v,got)}
 }
}
