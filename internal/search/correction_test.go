package search

import (
 "context"
 "errors"
 "reflect"
 "testing"
 "time"
)
func TestCorrections(t *testing.T){
 for _,tc:=range []struct{q,want string}{{"ghbdtn","привет"},{"руддщ","hello"},{"remont kvartiry","ремонт квартиры"},{"ремнот телефона","ремонт телефона"},{"купть ноутбук","купить ноутбук"}}{
  got:=corrections(tc.q);found:=false;for _,v:=range got{if v==tc.want{found=true}};if !found||len(got)>2{t.Fatal(tc,got)}
 }
 for _,q:=range []string{"BMW X5","site:example.org remont","\"remont\"","foo OR bar","ремонт -доставка","abc рус","x","a/b","https://example.org","word1",""}{if got:=corrections(q);len(got)!=0{t.Fatal(q,got)}}
 if oneEdit("ремонт","ремонт")||!oneEdit("ремнот","ремонт")||!oneEdit("ремон","ремонт")||oneEdit("abc","xyz"){t.Fatal("edit distance")}
}
func TestSuggestionSearch(t *testing.T){
 for _,tc:=range []struct{mode string;calls []string;want string;wantErr bool}{
  {"exact",[]string{"ghbdtn"},"",false},
  {"verified",[]string{"ghbdtn","привет"},"привет",false},
  {"none",append([]string{"ghbdtn"},corrections("ghbdtn")...),"",false},
  {"probe error",[]string{"ghbdtn","привет"},"",false},
  {"original error",[]string{"ghbdtn"},"",true},
 }{t.Run(tc.mode,func(t *testing.T){
  var calls []string
  got,e:=searchWithSuggestion(context.Background(),"ghbdtn",func(ctx context.Context,q string)([]Hit,error){
   calls=append(calls,q);deadline,ok:=ctx.Deadline();if !ok||time.Until(deadline)>500*time.Millisecond{t.Fatal("unbounded")}
   if tc.mode=="original error"||tc.mode=="probe error"&&len(calls)>1{return nil,ErrUnavailable}
   if tc.mode=="exact"||tc.mode=="verified"&&q=="привет"{return []Hit{{DocumentID:1}},nil};return nil,nil
  });if (e!=nil)!=tc.wantErr||got.Suggestion!=tc.want||!reflect.DeepEqual(calls,tc.calls){t.Fatal(got,e,calls)}
  if tc.mode!="exact"&&len(got.Hits)!=0{t.Fatal("substituted hits")}
 })}
}
func TestSuggestionDeadline(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),50*time.Millisecond);defer cancel();calls:=0
 got,e:=searchWithSuggestion(ctx,"ghbdtn",func(context.Context,string)([]Hit,error){calls++;return nil,nil});if e!=nil||got.Suggestion!=""||calls!=1{t.Fatal(got,e,calls)}
 _,e=searchWithSuggestion(ctx,"x",func(context.Context,string)([]Hit,error){return nil,ErrBusy});if !errors.Is(e,ErrBusy){t.Fatal(e)}
}
func TestSuggestionPublicationGate(t *testing.T){
 calls:=0
 b:=backendFunc(func(_ context.Context,t []Term,_ []Term,_ string,_ int)([]Hit,error){calls++;if t[0].Text!="привет"{return nil,nil};return []Hit{{DocumentID:1,RevisionID:10,SiteID:1,Host:"example.org",URL:"https://example.org/",Title:"привет"}},nil})
 p:=policyFunc(func(rs []Revision)([]bool,error){return make([]bool,len(rs)),nil})
 e,_:=New(b,p,1);got,err:=e.SearchDetailed(context.Background(),"ghbdtn");if err!=nil||got.Suggestion!=""||len(got.Hits)!=0||calls<2{t.Fatal(got,err,calls)}
}
