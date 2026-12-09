package ai
import("encoding/json";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestCostMicro(t *testing.T){
 for s,want:=range map[string]int64{"0":0,"0.0000001":1,"1.1234567":1123457,"5.25":5250000}{
 got,e:=costMicro(json.Number(s));if e!=nil||got!=want{t.Fatal(s,got,e)}
 }
 for _,s:=range []string{"","-1","1e3","1/2","NaN","10000000000000"}{if _,e:=costMicro(json.Number(s));e==nil{t.Fatal(s)}}
}
func TestSelection(t *testing.T){
 hits:=[]search.Hit{{Snippet:"This exact quotation is present in the search snippet."}}
 if _,e:=validateSelection(`{"excerpts":[{"id":1,"quote":"This exact quotation is present"}]}`,hits);e!=nil{t.Fatal(e)}
 for _,raw:=range []string{`{"excerpts":[{"id":2,"quote":"This exact quotation is present"}]}`,`{"excerpts":[{"id":1,"quote":"Invented quotation is not present"}]}`,`{"excerpts":null}`,`{"excerpts":[],"Excerpts":[{"id":1,"quote":"This exact quotation is present"}]}`,`{"excerpts":[],"answer":"unverified"}`}{if _,e:=validateSelection(raw,hits);e==nil{t.Fatal(raw)}}
}
