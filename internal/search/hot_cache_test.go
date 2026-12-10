package search

import("testing";"time";"context";"fmt";"github.com/venomimonstro/Olya_poisk_new/internal/publication")
func TestHotCachePromotionAndAbsoluteExpiry(t *testing.T){
 c:=newCandidateCache();now:=time.Now();k:=cacheKey{1};h:=rankHit(1,1,"one.example","test")
 c.put(k,[][]Hit{{h}},now,now)
 for i:=1;i<=hotCacheReads;i++{if _,ok:=c.get(k,now.Add(time.Duration(i)*time.Second));!ok{t.Fatal("cold miss")}}
 if _,ok:=c.get(k,now.Add(20*time.Second));!ok{t.Fatal("hot miss")}
 if _,ok:=c.get(k,now.Add(hotCacheTTL));ok{t.Fatal("sliding expiration")}
}
func TestHotCacheStillChecksPublication(t *testing.T){
 h:=rankHit(1,1,"one.example","test")
 registry:=rankRegistry(t,h);calls:=0
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){calls++;return []Hit{h},nil}),registry,1)
 for i:=0;i<=hotCacheReads;i++{p,err:=e.SearchPage(context.Background(),"test",1);if err!=nil||len(p.Hits)!=1{t.Fatal(p,err)}}
 if calls!=1{t.Fatal("hot retrieval was not reused",calls)}
 if err:=registry.Apply(publication.Event{Version:2,DocumentID:1});err!=nil{t.Fatal(err)}
 p,err:=e.SearchPage(context.Background(),"test",1);if err!=nil||len(p.Hits)!=0||calls<1||calls>3{t.Fatal(p,err,calls)}
}
func TestAvailablePages(t *testing.T){
 var hits []Hit;for i:=1;i<=27;i++{hits=append(hits,rankHit(int64(i),int64(i),fmt.Sprintf("s%d.example",i),"ремонт"))}
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return hits,nil}),rankRegistry(t,hits...),1)
 for _,n:=range []int{1,2,3,4}{p,err:=e.SearchPage(context.Background(),"ремонт",n);if err!=nil||p.AvailablePages!=3||p.HasNext!=(n<3){t.Fatal(n,p,err)}}
}
