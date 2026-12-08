package governor
import("math";"testing")
func TestSensorParsing(t *testing.T){
 total,idle,e:=cpu("cpu 10 20 30 100 40 2 3 4 1 1\n");if e!=nil||total!=209||idle!=140{t.Fatal(total,idle,e)}
 m,e:=memory("MemTotal: 1000 kB\nMemAvailable: 400 kB\n");if e!=nil||math.Abs(m-.6)>1e-9{t.Fatal(m,e)}
 if _,e=memory("MemTotal: 1000 kB\n");e==nil{t.Fatal("missing memory accepted")}
 v,e:=pressure("some avg10=12.50 avg60=1.0 avg300=0.0 total=123\n");if e!=nil||v!=.125{t.Fatal(v,e)}
 if _,e=pressure("some avg10=NaN");e==nil{t.Fatal("NaN accepted")}
 a:=counters{Instance:"abc",Counts:make([]uint64,7)}
 b:=counters{Instance:"abc",Requests:20,Busy:1,Counts:[]uint64{0,0,0,19,0,0,1}}
 p,errRate,e:=searchDelta(a,b);if e!=nil||p!=200||errRate!=.05{t.Fatal(p,errRate,e)}
 b.Instance="new";if _,_,e=searchDelta(a,b);e==nil{t.Fatal("process restart accepted")}
 b.Instance="abc";b.Requests=21;if _,_,e=searchDelta(a,b);e==nil{t.Fatal("inconsistent histogram accepted")}
}
