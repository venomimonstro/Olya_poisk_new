package servicerun

import("context";"errors";"time")

// One loop owns one active lease. All share the durable scheduler budget.
// Failure backoff occurs per loop. No detached goroutines.
func RunCrawlers(ctx context.Context,count int,q Claimant,r Crawler,p Processor)error{
 return RunCrawlersWithControl(ctx,count,q,r,p,false)
}
func RunCrawlersWithControl(ctx context.Context,count int,q Claimant,r Crawler,p Processor,adaptive bool)error{
 if q==nil||r==nil||p==nil{return errors.New("missing crawl loop dependency")}
 if count<1||count>8{return errors.New("invalid crawl concurrency")}
 services:=make([]func(context.Context)error,0,count)
 control:=newCrawlControl(count)
 step:=CrawlStep(q,r,p)
 if adaptive{step=control.wrap(step)}
 for i:=0;i<count;i++{
  loop,e:=NewLoop(Config{100*time.Millisecond,time.Second,27*time.Second,30*time.Second},step);if e!=nil{return e}
  services=append(services,loop.Run)
 }
 return together(ctx,services...)
}
