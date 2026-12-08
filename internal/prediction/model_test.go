package prediction

import("context";"math";"reflect";"testing";"time")
func TestModelBounds(t *testing.T){
 var stable,active Profile
 for i:=0;i<80;i++{var e error;stable,e=stable.Observe(Day,false);if e!=nil{t.Fatal(e)};active,e=active.Observe(Day,true);if e!=nil{t.Fatal(e)}}
 if stable.Samples!=64||active.Samples!=64||!stable.Valid()||!active.Valid(){t.Fatal(stable,active)}
 for _,tc:=range []struct{name,kind string;p,g Profile;change bool;weight int;base,want time.Duration}{
  {"cold","unknown",Profile{},Profile{},false,0,30*Day,30*Day},
  {"stable","article",stable,Profile{},false,0,30*Day,60*Day},
  {"active","article",active,Profile{},true,0,30*Day,15*Day},
  {"prior","article",Profile{},active,false,0,30*Day,15*Day},
  {"stable prior","article",Profile{},stable,false,0,30*Day,30*Day},
  {"changed","article",stable,Profile{},true,0,30*Day,30*Day},
  {"product","product",stable,Profile{},false,0,60*Day,14*Day},
  {"demand","article",Profile{},Profile{},false,100,20*Day,15*Day},
 }{t.Run(tc.name,func(t *testing.T){got,e:=Recommend(tc.base,tc.p,tc.g,tc.kind,tc.change,tc.weight);if e!=nil||got!=tc.want{t.Fatal(got,e,tc.want)}})}
 if _,e:=stable.Observe(time.Second,true);e==nil{t.Fatal("short sample accepted")}
 if _,e:=Recommend(Day,Profile{Samples:1,Hazard:math.NaN()},Profile{},"unknown",false,0);e==nil{t.Fatal("NaN accepted")}
}
func TestReplayDeterminism(t *testing.T){
 traces:=[]Trace{{ID:2,Origin:1,Kind:"article",Versions:make([]int64,366)},{ID:1,Origin:1,Kind:"product",Versions:make([]int64,366)}}
 for i:=0;i<366;i++{traces[0].Versions[i]=1;traces[1].Versions[i]=int64(i/3+1)}
 a,e:=Replay(context.Background(),traces,1);if e!=nil{t.Fatal(e)}
 traces[0],traces[1]=traces[1],traces[0];b,e:=Replay(context.Background(),traces,1);if e!=nil||!reflect.DeepEqual(a,b){t.Fatal(a,b,e)}
 for _,s:=range []ReplayStats{a.Baseline,a.Candidate}{if s.First!=2||s.Requests>366||s.Changed>s.Requests||s.UnknownPageDays+s.StalePageDays>s.TotalPageDays{t.Fatal(s)}}
 traces[0].Versions[0]=0;if _,e=Replay(context.Background(),traces,1);e==nil{t.Fatal("missing observation accepted")}
}
