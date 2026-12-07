package search

import (
 "context"
 "errors"
 "reflect"
 "testing"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
)

func TestDistinctBranches(t *testing.T){
 p,e:=Parse(`ремонт квартиры OR квартиры ремонт ремонт OR "ремонт квартиры"`);if e!=nil{t.Fatal(e)}
 got:=distinctBranches(p.Branches)
 if len(got)!=2||len(got[0])!=2||!got[1][0].Phrase{t.Fatal(got)}
}
func TestQualitySignals(t *testing.T){
 p,e:=Parse(`ремонт квартиры`);if e!=nil{t.Fatal(e)};b:=p.Branches[0]
 exact:=qualityMultiplier(b,Hit{Title:"Ремонт квартиры в Москве",Snippet:"Ремонт квартиры"})
 reversed:=qualityMultiplier(b,Hit{Title:"Квартиры под ремонт",Snippet:"Ремонт квартиры"})
 stuffed:=qualityMultiplier(b,Hit{Title:"ремонт ремонт ремонт ремонт ремонт ремонт квартиры квартиры"})
 if !(exact>reversed&&reversed>1&&stuffed<1)||exact>1.26{t.Fatal(exact,reversed,stuffed)}
 if qualityMultiplier(b,Hit{Title:"Отделочные работы"})!=1{t.Fatal("neutral morphology match penalized")}
 p,_=Parse(`"ремонт квартиры"`);if qualityMultiplier(p.Branches[0],Hit{Title:"ремонт квартиры"})<=qualityMultiplier(p.Branches[0],Hit{Title:"квартиры ремонт"}){t.Fatal("phrase feature")}
}
func rankHit(id,site int64,host,title string)Hit{return Hit{DocumentID:id,RevisionID:id+100,SiteID:site,Host:host,URL:"https://"+host+"/",Title:title}}
func rankRegistry(t *testing.T,hits ...Hit)*publication.Registry{
 t.Helper();r,e:=publication.New(100);if e!=nil{t.Fatal(e)};entries:=map[int64]int64{};for _,h:=range hits{entries[h.DocumentID]=h.RevisionID}
 if e=r.Replace(1,entries,time.Now());e!=nil{t.Fatal(e)};return r
}
func TestRankingEndToEnd(t *testing.T){
 spam:=rankHit(1,1,"spam.example","ремонт ремонт ремонт ремонт ремонт ремонт квартиры квартиры")
 exact:=rankHit(2,2,"good.example","Ремонт квартиры")
 reversed:=rankHit(3,3,"other.example","Квартиры под ремонт")
 hidden:=rankHit(4,4,"hidden.example","Ремонт квартиры")
 calls:=0
 b:=backendFunc(func(_ context.Context,terms,excluded []Term,site string,n int)([]Hit,error){calls++;if len(terms)!=2||len(excluded)!=1{t.Fatal(terms,excluded)};return []Hit{hidden,spam,reversed,exact},nil})
 e,_:=New(b,rankRegistry(t,spam,exact,reversed),1)
 hits,err:=e.Search(context.Background(),`ремонт квартиры OR квартиры ремонт -бесплатно`)
 if err!=nil||calls!=1||!reflect.DeepEqual(hits,[]Hit{exact,reversed,spam}){t.Fatal(hits,err,calls)}
}
func TestHostDiversity(t *testing.T){
 a:=rankHit(1,1,"same.example","test");b:=rankHit(2,2,"same.example","test");c:=rankHit(3,3,"same.example","test");d:=rankHit(4,4,"other.example","test")
 backend:=backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return []Hit{a,b,c,d},nil})
 e,_:=New(backend,rankRegistry(t,a,b,c,d),1)
 got,err:=e.Search(context.Background(),"test");if err!=nil||!reflect.DeepEqual(got,[]Hit{a,b,d,c}){t.Fatal(got,err)}
 got,err=e.SearchOrigin(context.Background(),"test","https://same.example");if err!=nil||!reflect.DeepEqual(got,[]Hit{a,b,c}){t.Fatal(got,err)}
}
func TestConflictingRevision(t *testing.T){
 h:=rankHit(1,1,"same.example","test");calls:=0
 backend:=backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){calls++;v:=h;if calls==2{v.Title="conflict"};return []Hit{v},nil})
 e,_:=New(backend,rankRegistry(t,h),1)
 if _,err:=e.Search(context.Background(),"test OR other");!errors.Is(err,ErrUnavailable){t.Fatal(err)}
}
