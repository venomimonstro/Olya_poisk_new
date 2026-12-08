package indexwriter

import(
 "context"
 "errors"
 "sort"
 "github.com/venomimonstro/Olya_poisk_new/internal/shardroute"
)
type ShardIndex interface{
 ReconcileIndex
 EnginePage(context.Context,int64,int)([]int64,error)
}
// ShardedIndex is an immutable-layout experimental maintenance adapter.
// All exact inspections cover every shard, including off-route duplicates.
// No publication authority, migration or activation is provided here.
type ShardedIndex struct{layout shardroute.Layout;shards []ShardIndex}
func NewShardedIndex(layout shardroute.Layout,shards []ShardIndex)(*ShardedIndex,error){
 if !layout.Valid()||len(shards)!=len(layout.Shards){return nil,errors.New("invalid shard writer")}
 for _,s:=range shards{if s==nil{return nil,errors.New("missing shard writer")}}
 return &ShardedIndex{layout.Clone(),append([]ShardIndex(nil),shards...)},nil
}
func(s *ShardedIndex) Inspect(ctx context.Context,id int64)(IndexState,error){
 target,e:=s.layout.Route(id);if e!=nil{return IndexState{},e}
 var out IndexState
 for i,b:=range s.shards{
  st,e:=b.Inspect(ctx,id);if e!=nil||ctx.Err()!=nil{return IndexState{},errors.New("incomplete shard inspection")}
  if st.Found{if i!=target||out.Found{return IndexState{},errors.New("misrouted or duplicate revision")};out=st}
 }
 return out,nil
}
func(s *ShardedIndex) WriteVerified(ctx context.Context,r Record)error{
 target,e:=s.layout.Route(r.RevisionID);if e!=nil{return e}
 if _,e=s.Inspect(ctx,r.RevisionID);e!=nil{return e}
 if e=s.shards[target].WriteVerified(ctx,r);e!=nil{return e}
 got,e:=s.Inspect(ctx,r.RevisionID)
 if e!=nil||!got.Found||got.DocumentID!=r.DocumentID||got.Digest!=r.Digest||got.Active!=1{return errors.New("sharded write verification failed")}
 return nil
}
func(s *ShardedIndex) DeleteVerified(ctx context.Context,id int64)error{
 target,e:=s.layout.Route(id);if e!=nil{return e}
 st,e:=s.Inspect(ctx,id);if e!=nil{return e}
 if st.Found{if e=s.shards[target].DeleteVerified(ctx,id);e!=nil{return e}}
 st,e=s.Inspect(ctx,id);if e!=nil||st.Found{return errors.New("sharded absence not verified")}
 return nil
}
func(s *ShardedIndex) EnginePage(ctx context.Context,after int64,limit int)([]int64,error){
 if after<0||limit<1||limit>50{return nil,errors.New("invalid shard cursor")}
 out:=make([]int64,0,len(s.shards)*limit)
 for i,b:=range s.shards{
  page,e:=b.EnginePage(ctx,after,limit);if e!=nil||ctx.Err()!=nil||len(page)>limit{return nil,errors.New("incomplete shard page")}
  last:=after
  for _,id:=range page{
   target,e:=s.layout.Route(id);if e!=nil||target!=i||id<=last{return nil,errors.New("invalid shard page routing")}
   last=id;out=append(out,id)
  }
 }
 sort.Slice(out,func(i,j int)bool{return out[i]<out[j]})
 for i:=1;i<len(out);i++{if out[i]<=out[i-1]{return nil,errors.New("duplicate revision")}}
 if len(out)>limit{out=out[:limit]};return out,nil
}
