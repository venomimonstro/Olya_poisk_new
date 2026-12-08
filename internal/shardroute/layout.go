// Package shardroute defines a bounded immutable rendezvous routing layout.
// It is independent of storage and publication authority.
package shardroute

import(
 "crypto/sha256"
 "encoding/binary"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "strings"
)
const Version=1
const MaxShards=4
var name=regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
type Layout struct{
 Version int `json:"version"`
 Epoch int64 `json:"epoch"`
 Shards []string `json:"shards"`
}
func(l Layout)Valid()bool{
 if l.Version!=Version||l.Epoch<1||len(l.Shards)<1||len(l.Shards)>MaxShards{return false}
 for i,s:=range l.Shards{if !name.MatchString(s)||i>0&&l.Shards[i-1]>=s{return false}}
 return true
}
func Parse(raw string)(Layout,error){
 var l Layout
 if len(raw)>4096{return l,errors.New("layout size")}
 d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&l)!=nil||d.Decode(&extra)!=io.EOF||!l.Valid(){return Layout{},errors.New("invalid shard layout")}
 return l,nil
}
func(l Layout)Clone()Layout{l.Shards=append([]string(nil),l.Shards...);return l}
// Epoch fences the layout, but is not included in the hash: changing epoch
// alone does not move data. Adding/removing a name moves only affected IDs.
func(l Layout)Route(id int64)(int,error){
 if !l.Valid()||id<1{return -1,errors.New("invalid shard route")}
 var key [8]byte;binary.BigEndian.PutUint64(key[:],uint64(id))
 best:=uint64(0);chosen:=0
 for i,s:=range l.Shards{
  h:=sha256.New();h.Write([]byte("aionet-rendezvous-v1\x00"));h.Write(key[:]);h.Write([]byte(s))
  v:=binary.BigEndian.Uint64(h.Sum(nil)[:8])
  if i==0||v>best{best=v;chosen=i}
 }
 return chosen,nil
}
type Move struct{Revision int64 `json:"revision"`;From string `json:"from"`;To string `json:"to"`}
type Plan struct{
 OldEpoch,NewEpoch int64
 Checked,Moved int
 Counts map[string]int
 Moves []Move
}
// PlanPage is an offline, bounded movement manifest. No index mutations,
// publication change, implicit migration or dual-write.
func PlanPage(old,next Layout,ids []int64)(Plan,error){
 out:=Plan{OldEpoch:old.Epoch,NewEpoch:next.Epoch,Counts:map[string]int{},Moves:[]Move{}}
 if !old.Valid()||!next.Valid()||next.Epoch<=old.Epoch||len(ids)>10000{return Plan{},errors.New("invalid movement plan")}
 for _,s:=range next.Shards{out.Counts[s]=0}
 var last int64
 for _,id:=range ids{
  if id<=last{return Plan{},errors.New("unordered revision IDs")};last=id
  a,_:=old.Route(id);b,_:=next.Route(id);from,to:=old.Shards[a],next.Shards[b]
  out.Counts[to]++;out.Checked++
  if from!=to{out.Moved++;out.Moves=append(out.Moves,Move{id,from,to})}
 }
 return out,nil
}
