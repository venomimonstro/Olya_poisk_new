package governor

import("fmt";"testing";"time")

func TestOverrideTTL(t *testing.T){
 now:=time.Unix(1800000000,0).UTC()
 raw:=func(limit int,from,to time.Time)string{return fmt.Sprintf(`{"schema":1,"limit":%d,"issued_at":%q,"expires_at":%q}`,limit,from.Format(time.RFC3339),to.Format(time.RFC3339))}
 v,e:=ParseOverride(raw(1,now,now.Add(time.Minute)),4,now);if e!=nil||v==nil||v.Limit!=1{t.Fatal(v,e)}
 for _,s:=range []string{raw(5,now,now.Add(time.Minute)),raw(1,now,now.Add(2*time.Hour)),raw(1,now.Add(time.Second),now.Add(time.Minute)),raw(1,now,now.Add(time.Minute))+"{}"}{if _,e=ParseOverride(s,4,now);e==nil{t.Fatal("invalid override accepted")}}
 if v,e=ParseOverride(raw(0,now.Add(-time.Minute),now),4,now);e!=nil||v!=nil{t.Fatal(v,e)}
}
