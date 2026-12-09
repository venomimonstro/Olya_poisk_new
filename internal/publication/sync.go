package publication

import (
 "context"
 "errors"
 "sync"
 "time"
)

const BatchLimit = 1024

// Source returns data and clock from the same authoritative database snapshot.
// A missing event range is recoverable only by loading a full snapshot.
type Source interface {
 Snapshot(context.Context, int) (int64, map[int64]int64, error)
 Events(context.Context, int64, int) (int64, []Event, error)
}

type Synchronizer struct {
 mu sync.Mutex
 registry *Registry
 source Source
}

func NewSynchronizer(r *Registry, s Source) (*Synchronizer,error) {
 if r==nil || s==nil { return nil,errors.New("missing publication dependency") }
 return &Synchronizer{registry:r,source:s},nil
}

func (r *Registry) cursor() (int64,bool) {
 r.mu.RLock(); defer r.mu.RUnlock()
 return r.version,r.valid && fresh(r.observed,time.Now())
}
func (r *Registry) invalidate() { r.mu.Lock(); r.invalidateLocked(); r.mu.Unlock() }

// Step is serialized. A known gap immediately invalidates the registry. A
// database failure does not refresh its lease; existing results expire at TTL.
// Never confirm a prefix of a backlog as if it were the source head.
func (s *Synchronizer) Step(ctx context.Context) error {
 s.mu.Lock(); defer s.mu.Unlock()
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 cursor,valid:=s.registry.cursor()
 if !valid { return s.reload(ctx) }
 observed:=time.Now()
 head,events,err:=s.source.Events(ctx,cursor,BatchLimit)
 if err!=nil{return err}
 if ctx.Err()!=nil{return ctx.Err()}
 if head<cursor {s.registry.invalidate();return errors.New("publication clock rollback")}
 if head-cursor>BatchLimit || int64(len(events))!=head-cursor {
  s.registry.invalidate();return s.reload(ctx)
 }
 // Verify the complete batch before changing any visible pointer.
 for i,e:=range events {
  if e.Version!=cursor+int64(i)+1 || e.DocumentID<=0 || e.RevisionID<0 {
   s.registry.invalidate();return s.reload(ctx)
  }
 }
 // Apply under a single registry lock so readers never see a partial batch.
 r:=s.registry;r.mu.Lock();defer r.mu.Unlock()
 if !r.valid || r.version!=cursor || !fresh(observed,time.Now()) || observed.Before(r.observed) {
  r.invalidateLocked();return errors.New("publication state changed during synchronization")
 }
 for _,e:=range events {
  if e.RevisionID==0 {delete(r.entries,e.DocumentID)} else {
   if _,ok:=r.entries[e.DocumentID];!ok&&len(r.entries)>=r.limit {r.invalidateLocked();return errors.New("publication capacity exceeded")}
   r.entries[e.DocumentID]=e.RevisionID
  }
 }
 r.version=head;r.observed=observed
 return nil
}
func(s *Synchronizer) reload(ctx context.Context) error {
 // Reload is called only for an invalid, expired or incomplete snapshot.
 // Drop the obsolete allocation before reading the next one.
 s.registry.invalidate()
 observed:=time.Now();head,entries,err:=s.source.Snapshot(ctx,s.registry.limit)
 if err!=nil{return err};if ctx.Err()!=nil{return ctx.Err()}
 // PostgresSource allocates a private map per Snapshot and never retains it.
 // Other Source implementations retain the defensive copy contract.
 switch s.source.(type){
 case PostgresSource,*PostgresSource:
  return s.registry.replace(head,entries,observed,true)
 default:
  return s.registry.Replace(head,entries,observed)
 }
}
