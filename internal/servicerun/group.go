package servicerun

import (
 "context"
 "errors"
 "sync"
)

// RunData runs the data-plane loops together until cancellation. A loop
// startup error cancels its peers. It never leaves detached goroutines.
func(d DataLoops) Run(ctx context.Context)error{
 loops:=[]*Loop{d.Recover,d.Refresh,d.Index}
 seen:=map[*Loop]bool{}
 for _,l:=range loops{if l==nil||seen[l]{return errors.New("invalid data service loops")};seen[l]=true}
 if d.Governor!=nil{return together(ctx,d.Recover.Run,d.Refresh.Run,d.Index.Run,d.Governor.Run)}
 return together(ctx,d.Recover.Run,d.Refresh.Run,d.Index.Run)
}

func together(ctx context.Context,services ...func(context.Context)error)error{
 ctx,cancel:=context.WithCancel(ctx);defer cancel()
 var wg sync.WaitGroup
 errs:=make(chan error,len(services))
 for _,service:=range services{
  wg.Add(1)
  go func(run func(context.Context)error){
   defer wg.Done()
   err:=run(ctx)
   if err!=nil{errs<-err}
   // All services are required; unexpected early return also stops peers.
   cancel()
  }(service)
 }
 wg.Wait();close(errs)
 var result error
 for err:=range errs{result=errors.Join(result,err)}
 return result
}
