package main

import (
 "context"
 "math"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestNormalize(t *testing.T){
 for _,x:=range []string{"","***",strings.Repeat("x",65),strings.Repeat("a ",25)}{if _,e:=normalize(x);e==nil{t.Fatalf("accepted %q",x)}}
 q,e:=normalize("Ремонт BMW | @body");if e!=nil||q!="ремонт bmw body"{t.Fatalf("%q %v",q,e)}
}
func TestMetrics(t *testing.T){
 n,r:=metrics([]int64{1,2},map[int64]int{1:3,2:1});if math.Abs(n-1)>1e-9||r!=1{t.Fatal(n,r)}
 n,r=metrics([]int64{1,1},map[int64]int{1:3,2:1});if n>=1||r!=.5{t.Fatal(n,r)}
}
func TestPercentile(t *testing.T){if pct([]float64{3,1,2},.95)!=3{t.Fatal("percentile")}}
func TestLocalOnly(t *testing.T){
 for _,x:=range []string{"http://example.com:9308","http://localhost:9308","http://127.0.0.1:9308/path","http://user@127.0.0.1:9308"}{if _,e:=newClient(x,"","");e==nil{t.Fatal(x)}}
}
func TestSearchContract(t *testing.T){
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.URL.Path!="/search"{t.Error(r.URL.Path)};w.Write([]byte("{\"hits\":{\"hits\":[{\"_id\":1}]}}"))}));defer s.Close()
 c,e:=newClient(s.URL,"","");if e!=nil{t.Fatal(e)};ids,e:=c.search(context.Background(),"oly_lab_test","ремонт");if e!=nil||len(ids)!=1||ids[0]!=1{t.Fatal(ids,e)}
}
func TestRejectRedirect(t *testing.T){
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,"http://example.com/",302)}));defer s.Close()
 c,e:=newClient(s.URL,"","");if e!=nil{t.Fatal(e)};if _,e=c.search(context.Background(),"oly_lab_test","ремонт");e==nil{t.Fatal("redirect accepted")}
}
func TestRejectPartialBulk(t *testing.T){
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Write([]byte("{\"errors\":false,\"items\":[]}"))}));defer s.Close()
 c,e:=newClient(s.URL,"","");if e!=nil{t.Fatal(e)};if e=c.bulk(context.Background(),"oly_lab_test",[]doc{{ID:1,Title:"test"}});e==nil{t.Fatal("partial bulk accepted")}
}
