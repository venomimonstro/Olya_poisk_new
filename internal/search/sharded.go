package search

import(
 "context"
 "errors"
 "sort"
 "sync"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/shardroute"
)
// ShardedBackend is a private experimental adapter. All shard reads must
// complete; no partial success, fallback to a different layout or retries.
// Policy is checked before rank fusion and the outer Engine checks again.
type ShardedBackend struct{
 layout shardroute.Layout
 shards []Backend
 policy Policy
 slots chan struct{}
}
func NewShardedBackend(layout shardroute.Layout,shards []Backend,policy Policy,parallel int)(*ShardedBackend,error){
 if !layout.Valid()||len(shards)!=len(layout.Shards)||policy==nil||parallel<1||parallel>4{return nil,errors.New("invalid shard reader")}
 for _,s:=range shards{if s==nil{return nil,errors.New("missing shard reader")}}
 return &ShardedBackend{layout.Clone(),append([]Backend(nil),shards...),policy,make(chan struct{},parallel)},nil
}
func(s *ShardedBackend) Retrieve(ctx context.Context,terms,excluded []Term,site string,limit int)([]Hit,error){
 if limit<1||limit>100||len(terms)==0||len(terms)+len(excluded)>24||site!=""&&!validHost(site){return nil,ErrQuery}
 select{case s.slots<-struct{}{}:default:return nil,ErrBusy}
 ctx,cancel:=context.WithTimeout(ctx,130*time.Millisecond);defer cancel()
 type reply struct{at int;hits []Hit;err error}
 ch:=make(chan reply,len(s.shards))
 // Exactly one bounded call per shard. Child goroutines share the caller's
 // deadline. Buffered channel prevents blocked sends after cancellation.
 var wg sync.WaitGroup;wg.Add(len(s.shards))
 for i,b:=range s.shards{go func(i int,b Backend){defer wg.Done();h,e:=b.Retrieve(ctx,terms,excluded,site,limit);ch<-reply{i,h,e}}(i,b)}
 // Keep admission occupied until all children actually return, even if a
 // faulty experimental adapter ignores cancellation. Bound outstanding work.
 completed:=0
 defer func(){if completed==len(s.shards){wg.Wait();<-s.slots}else{go func(){wg.Wait();<-s.slots}()}}()
 batches:=make([][]Hit,len(s.shards))
 for range s.shards{
  select{
  case <-ctx.Done():return nil,ErrUnavailable
  case v:=<-ch:
   completed++
   if v.err!=nil||len(v.hits)>limit{return nil,ErrUnavailable}
   batches[v.at]=v.hits
  }
 }
 refs:=make([]Revision,0,len(s.shards)*limit)
 seen:=map[int64]bool{}
 for i,batch:=range batches{
  for _,h:=range batch{
   at,e:=s.layout.Route(h.RevisionID)
   if e!=nil||at!=i||seen[h.RevisionID]||h.DocumentID<=0||h.SiteID<=0||!safeHit(h)||site!=""&&h.Host!=site{return nil,ErrUnavailable}
   seen[h.RevisionID]=true
   refs=append(refs,Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID})
  }
 }
 ok,e:=s.policy.Check(refs);if e!=nil||len(ok)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 type ranked struct{hit Hit;score float64}
 merged:=make([]ranked,0,len(refs));n:=0
 for _,batch:=range batches{
  rank:=0
  for _,h:=range batch{
   allowed:=ok[n];n++
   if !allowed{continue}
   // Local scores are not globally comparable. Reciprocal rank with
   // bounded lexical adjustment is a deliberately conservative experiment.
   merged=append(merged,ranked{h,qualityMultiplier(terms,h)/float64(61+rank)})
   rank++
  }
 }
 sort.Slice(merged,func(i,j int)bool{a,b:=merged[i],merged[j];if a.score!=b.score{return a.score>b.score};if a.hit.DocumentID!=b.hit.DocumentID{return a.hit.DocumentID<b.hit.DocumentID};return a.hit.RevisionID<b.hit.RevisionID})
 out:=make([]Hit,0,limit);docs:=map[int64]bool{}
 for _,v:=range merged{if docs[v.hit.DocumentID]{continue};docs[v.hit.DocumentID]=true;out=append(out,v.hit);if len(out)==limit{break}}
 refs=refs[:0];for _,h:=range out{refs=append(refs,Revision{DocumentID:h.DocumentID,RevisionID:h.RevisionID})}
 ok,e=s.policy.Check(refs);if e!=nil||len(ok)!=len(refs)||ctx.Err()!=nil{return nil,ErrUnavailable}
 kept:=out[:0];for i,h:=range out{if ok[i]{kept=append(kept,h)}}
 return kept,nil
}
