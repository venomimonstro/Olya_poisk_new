package search
import "testing"
func TestBrandTopicTierBeforeDiversity(t *testing.T){
 p,_:=Parse("bmw")
 var candidates []scored
 for i:=int64(1);i<=3;i++{candidates=append(candidates,scored{Hit{DocumentID:i,SiteID:1,Host:"example.org",Title:"BMW — обзор",URL:"https://example.org/bmw"},1})}
 candidates=append(candidates,scored{Hit{DocumentID:4,SiteID:2,Host:"other.org",Title:"Новости",Snippet:"Новости BMW",URL:"https://other.org/"},.9})
 got:=selectTopicalBrand(candidates,p,4)
 if len(got)!=4||got[3].DocumentID!=4{t.Fatal(got)}
}
