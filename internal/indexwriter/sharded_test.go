package indexwriter

import("context";"errors";"sort";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/shardroute")
type shardMemory struct{rows map[int64]IndexState;fail bool}
func(s *shardMemory)Inspect(_ context.Context,id int64)(IndexState,error){if s.fail{return IndexState{},errors.New("offline")};return s.rows[id],nil}
func(s *shardMemory)WriteVerified(_ context.Context,r Record)error{s.rows[r.RevisionID]=IndexState{true,r.DocumentID,r.Digest,1};return nil}
func(s *shardMemory)DeleteVerified(_ context.Context,id int64)error{delete(s.rows,id);return nil}
func(s *shardMemory)EnginePage(_ context.Context,after int64,limit int)([]int64,error){if s.fail{return nil,errors.New("offline")};var ids []int64;for id:=range s.rows{if id>after{ids=append(ids,id)}};sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]});if len(ids)>limit{ids=ids[:limit]};return ids,nil}
func TestShardedMutationAndAbsence(t *testing.T){
 l:=shardroute.Layout{Version:1,Epoch:1,Shards:[]string{"a","b"}}
 a,b:=&shardMemory{rows:map[int64]IndexState{}},&shardMemory{rows:map[int64]IndexState{}}
 s,e:=NewShardedIndex(l,[]ShardIndex{a,b});if e!=nil{t.Fatal(e)}
 ctx:=context.Background();rec:=Record{RevisionID:1,DocumentID:5,Digest:strings.Repeat("a",64)}
 if e=s.WriteVerified(ctx,rec);e!=nil{t.Fatal(e)}
 pos,_:=l.Route(1);all:=[]*shardMemory{a,b}
 if !all[pos].rows[1].Found||all[1-pos].rows[1].Found{t.Fatal("bad route")}
 page,e:=s.EnginePage(ctx,0,10);if e!=nil||len(page)!=1||page[0]!=1{t.Fatal(page,e)}
 all[1-pos].fail=true
 if e=s.DeleteVerified(ctx,1);e==nil||!all[pos].rows[1].Found{t.Fatal("absence cannot be verified")}
 all[1-pos].fail=false
 all[1-pos].rows[1]=all[pos].rows[1]
 if _,e=s.Inspect(ctx,1);e==nil{t.Fatal("duplicate not rejected")}
 if e=s.DeleteVerified(ctx,1);e==nil{t.Fatal("ambiguous delete")}
 delete(all[1-pos].rows,1)
 if e=s.DeleteVerified(ctx,1);e!=nil{t.Fatal(e)}
 got,e:=s.Inspect(ctx,1);if e!=nil||got.Found{t.Fatal(got,e)}
}
