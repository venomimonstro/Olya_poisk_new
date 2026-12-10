package search
import("context";"testing")
func TestContextBrandAndRegion(t *testing.T){
 p,_:=Parse("bmw")
 a:=Hit{DocumentID:1,RevisionID:11,Title:"Общие новости",URL:"https://example.org/news",Snippet:"Общие новости"}
 b:=Hit{DocumentID:2,RevisionID:12,Title:"BMW X5",URL:"https://example.org/cars/bmw-x5"}
 e:=Engine{presentation:presentationStub{Revision{DocumentID:1,RevisionID:11}:Presentation{Title:a.Title,Snippet:a.Snippet},Revision{DocumentID:2,RevisionID:12}:Presentation{Title:b.Title}}}
 got:=e.rerankPresentation(context.Background(),p,[]scored{{a,1},{b,.5}})
 if len(got)!=1||got[0].hit.DocumentID!=2{t.Fatal(got)}
 p,_=Parse("автосервис москва")
 if contextMultiplier(p,Presentation{Region:"Москва"})<=contextMultiplier(p,Presentation{Region:"Казань"}){t.Fatal("region boost")}
}
