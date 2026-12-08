package search
import("context";"errors";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/shardroute")
type shardReader struct{hits []Hit;err error}
func(s shardReader)Retrieve(context.Context,[]Term,[]Term,string,int)([]Hit,error){return s.hits,s.err}
type shardPolicy struct{denied int64;calls int;revokeOnSecond bool}
func(p *shardPolicy)Check(refs []Revision)([]bool,error){p.calls++;out:=make([]bool,len(refs));for i,r:=range refs{out[i]=r.RevisionID!=p.denied&&!(p.revokeOnSecond&&p.calls>=2)};return out,nil}
func TestShardMergeAndFailure(t *testing.T){
 l:=shardroute.Layout{Version:1,Epoch:1,Shards:[]string{"a","b"}}
 hits:=make([]Hit,2)
 for id:=int64(1);id<100&& (hits[0].RevisionID==0||hits[1].RevisionID==0);id++{i,_:=l.Route(id);hits[i]=Hit{DocumentID:id,RevisionID:id,SiteID:id,Host:"example.org",URL:"https://example.org/a",Title:"example"}}
 if hits[0].RevisionID==0||hits[1].RevisionID==0{t.Fatal("test routing")}
 readers:=[]Backend{shardReader{hits:[]Hit{hits[0]}},shardReader{hits:[]Hit{hits[1]}}}
 pol:=&shardPolicy{denied:hits[0].RevisionID}
 s,e:=NewShardedBackend(l,readers,pol,1);if e!=nil{t.Fatal(e)}
 got,e:=s.Retrieve(context.Background(),[]Term{{Text:"example"}},nil,"",10)
 if e!=nil||len(got)!=1||got[0]!=hits[1]||pol.calls!=2{t.Fatal(got,e,pol.calls)}
 pol=&shardPolicy{revokeOnSecond:true}
 s,_=NewShardedBackend(l,readers,pol,1);got,e=s.Retrieve(context.Background(),[]Term{{Text:"example"}},nil,"",10);if e!=nil||len(got)!=0{t.Fatal("revoke",got,e)}
 readers[1]=shardReader{err:errors.New("offline")};s,_=NewShardedBackend(l,readers,&shardPolicy{},1)
 if got,e=s.Retrieve(context.Background(),[]Term{{Text:"example"}},nil,"",10);e==nil||len(got)!=0{t.Fatal("partial",got,e)}
 readers[1]=shardReader{hits:[]Hit{hits[0]}};s,_=NewShardedBackend(l,readers,&shardPolicy{},1)
 if _,e=s.Retrieve(context.Background(),[]Term{{Text:"example"}},nil,"",10);e==nil{t.Fatal("wrong route")}
}
