package servicerun

import("context";"errors")

// One loop owns one active lease. All share the durable scheduler budget.
// Failure backoff occurs per loop. No detached goroutines.
func RunCrawlers(ctx context.Context,count int,q Claimant,r Crawler,p Processor)error{
 if count<1||count>8{return errors.New("invalid crawl concurrency")}
 services:=make([]func(context.Context)error,0,count)
 for i:=0;i<count;i++{
  loop,e:=NewCrawlLoop(q,r,p);if e!=nil{return e}
  services=append(services,loop.Run)
 }
 return together(ctx,services...)
}
