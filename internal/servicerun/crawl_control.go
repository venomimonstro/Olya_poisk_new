package servicerun
import("context";"sync";"time")
// Adaptive control acts BEFORE Claim; it never cancels active leases.
// Errors and long steps reduce pressure; eight prompt successful steps
// raise the ceiling by one. Idle polling also contracts to one worker.
type crawlControl struct{mu sync.Mutex;max,limit,active,good,bad,idle int;changed chan struct{}}
func newCrawlControl(max int)*crawlControl{return &crawlControl{max:max,limit:1,changed:make(chan struct{})}}
func(c *crawlControl) acquire(ctx context.Context)error{
 for{
  if e:=ctx.Err();e!=nil{return e}
  c.mu.Lock();if c.active<c.limit{c.active++;c.mu.Unlock();return nil};ch:=c.changed;c.mu.Unlock()
  select{case <-ch:case <-ctx.Done():return ctx.Err()}
 }
}
func(c *crawlControl) release(worked bool,e error,elapsed time.Duration){
 c.mu.Lock();defer c.mu.Unlock();c.active--
 switch{
 case e!=nil||elapsed>12*time.Second:
  c.good=0;c.idle=0;c.bad++
  if c.bad>=2{c.limit=(c.limit+1)/2;c.bad=0}
 case !worked:
  c.good=0;c.bad=0;c.idle++
  if c.idle>=4{if c.limit>1{c.limit--};c.idle=0}
 default:
  c.bad=0;c.idle=0;c.good++
  if c.good>=8{if c.limit<c.max{c.limit++};c.good=0}
 }
 close(c.changed);c.changed=make(chan struct{})
}
func(c *crawlControl)wrap(s Step)Step{return func(ctx context.Context)(bool,error){
 if e:=c.acquire(ctx);e!=nil{return false,e}
 start:=time.Now();worked,e:=s(ctx);c.release(worked,e,time.Since(start));return worked,e
}}
