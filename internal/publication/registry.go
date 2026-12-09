package publication

import (
 "errors"
 "sync"
 "time"
)
const SnapshotTTL=30*time.Second
type Event struct{ Version,DocumentID,RevisionID int64 }

// Registry uses one bounded map and a mutex. Zero revision means revocation.
// Freshness is renewed only after a trusted source-of-truth clock observation.
type Registry struct{
 mu sync.RWMutex
 entries map[int64]int64
 version int64
 observed time.Time
 valid bool
 limit int
}
func New(limit int)(*Registry,error){
 if limit<1||limit>3000000{return nil,errors.New("invalid registry limit")}
 return &Registry{limit:limit},nil
}
// invalidateLocked releases the obsolete map but retains the version fence.
// Caller must hold the write lock. Never serve from a discarded snapshot.
func(r *Registry) invalidateLocked(){r.valid=false;r.entries=nil}

// Replace preserves defensive copying for callers retaining their input.
func(r *Registry) Replace(version int64,entries map[int64]int64,observed time.Time)error{
 return r.replace(version,entries,observed,false)
}

// replace transfers ownership only for the freshly allocated PostgreSQL map.
// A caller using owned=true must never access the map after this call.
func(r *Registry) replace(version int64,entries map[int64]int64,observed time.Time,owned bool)error{
 r.mu.Lock();defer r.mu.Unlock()
 if version<0||version<r.version||len(entries)>r.limit||!fresh(observed,time.Now()){r.invalidateLocked();return errors.New("invalid snapshot")}
 next:=entries
 if !owned||next==nil{next=make(map[int64]int64,len(entries))}
 for k,v:=range entries{
  if k<=0||v<=0{r.invalidateLocked();return errors.New("invalid snapshot entry")}
  if !owned{next[k]=v}
 }
 // Validation can consume time on a large snapshot; check freshness again.
 if !fresh(observed,time.Now()){r.invalidateLocked();return errors.New("snapshot expired during validation")}
 r.entries=next;r.version=version;r.observed=observed;r.valid=true;return nil
}
// Apply must receive contiguous committed events. It does not renew freshness.
func(r *Registry) Apply(e Event)error{
 r.mu.Lock();defer r.mu.Unlock()
 if !r.valid||e.Version<=0||e.Version!=r.version+1||e.DocumentID<=0||e.RevisionID<0{
  r.invalidateLocked();return errors.New("publication gap or invalid event; reload required")
 }
 if e.RevisionID==0{delete(r.entries,e.DocumentID)}else{
  if _,ok:=r.entries[e.DocumentID];!ok&&len(r.entries)>=r.limit{r.invalidateLocked();return errors.New("registry capacity exceeded")}
  r.entries[e.DocumentID]=e.RevisionID
 }
 r.version=e.Version;return nil
}
// Confirm requires a fresh authoritative read of the source clock. If the
// clock is ahead, catch up events before confirmation; no local heartbeat.
func(r *Registry) Confirm(version int64,observed time.Time)error{
 r.mu.Lock();defer r.mu.Unlock()
 if !r.valid||version!=r.version||observed.Before(r.observed)||!fresh(observed,time.Now()){
  r.invalidateLocked();return errors.New("publication clock not synchronized")
 }
 r.observed=observed;return nil
}
func fresh(observed,now time.Time)bool{
 return !observed.IsZero()&&!observed.After(now)&&now.Sub(observed)<SnapshotTTL
}
func(r *Registry) Allowed(documentID,revisionID int64)bool{
 r.mu.RLock();defer r.mu.RUnlock()
 return r.valid&&documentID>0&&revisionID>0&&fresh(r.observed,time.Now())&&r.entries[documentID]==revisionID
}
