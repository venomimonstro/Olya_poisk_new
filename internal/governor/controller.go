package governor

import("context";"errors";"log";"sync";"time")

type Source interface{Sample(context.Context)Sample}
type Controller struct{mu sync.Mutex;state State;maximum,active int;apply bool;source Source; overridePath string; override *Override; overrideBad bool}
func New(source Source,maximum int,apply bool)(*Controller,error){
 if source==nil||maximum<1||maximum>15{return nil,errors.New("invalid governor")}
 return &Controller{source:source,maximum:maximum,apply:apply},nil
}
// SetOverrideFile is bootstrap-only, before Run and TryStart.
func(c *Controller) SetOverrideFile(path string){c.overridePath=path}
// TryStart never blocks a lease timeout waiting for resources. Release is
// called after the whole existing step. Already started work is untouched.
func(c *Controller) TryStart()(func(),bool){
 c.mu.Lock();defer c.mu.Unlock()
 limit:=c.maximum
 if c.apply{limit=c.state.Limit;if c.state.Last.IsZero()||time.Since(c.state.Last)>15*time.Second||time.Now().Before(c.state.Last)||c.overrideBad{limit=0};if c.override!=nil&&time.Now().Before(c.override.ExpiresAt){limit=min(limit,c.override.Limit)}}
 if c.active>=limit{return nil,false}
 c.active++
 var once sync.Once
 return func(){once.Do(func(){c.mu.Lock();c.active--;c.mu.Unlock()})},true
}
func(c *Controller) Run(ctx context.Context)error{
 ticker:=time.NewTicker(5*time.Second);defer ticker.Stop()
 for{
  if ctx.Err()!=nil{return nil}
  sample:=c.source.Sample(ctx)
  now:=time.Now();cap,e:=ReadOverride(c.overridePath,c.maximum,now)
  c.mu.Lock();old:=c.state;oldCap,oldBad:=c.override,c.overrideBad;c.state=Decide(old,sample,c.maximum,now);next:=c.state;c.override,c.overrideBad=cap,e!=nil;c.mu.Unlock()
  changed:=oldBad!=(e!=nil)||(oldCap==nil)!=(cap==nil)||oldCap!=nil&&cap!=nil&&*oldCap!=*cap
  if changed{if e!=nil{log.Print("resource governor override rejected")}else if cap==nil{log.Print("resource governor override cleared or expired")}else{log.Printf("resource governor override cap=%d expires=%s",cap.Limit,cap.ExpiresAt.UTC().Format(time.RFC3339))}}
  if old.Limit!=next.Limit||old.Reason!=next.Reason{log.Printf("resource governor apply=%t recommended=%d reason=%s",c.apply,next.Limit,next.Reason)}
  select{case <-ctx.Done():return nil;case <-ticker.C:}
 }
}
