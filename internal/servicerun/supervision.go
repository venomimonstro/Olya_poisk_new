package servicerun

import (
 "context"
 "errors"
 "sync"
)

var errUnexpectedServiceExit = errors.New("required service exited before shutdown")

// A required service returning nil while the parent is active is a failure,
// not a successful shutdown. Do not hide the first failure during cancellation.
func together(parent context.Context, services ...func(context.Context) error) error {
 if len(services)==0 { return errors.New("no required services") }
 for _,run:=range services { if run==nil { return errors.New("missing required service") } }
 ctx,cancel:=context.WithCancel(parent);defer cancel()
 var wg sync.WaitGroup
 errs:=make(chan error,len(services))
 for _,service:=range services {
  wg.Add(1)
  go func(run func(context.Context)error){
   defer wg.Done()
   err:=run(ctx)
   if err==nil&&ctx.Err()==nil {err=errUnexpectedServiceExit}
   if err!=nil {errs<-err}
   cancel()
  }(service)
 }
 wg.Wait();close(errs)
 var result error
 for err:=range errs {result=errors.Join(result,err)}
 return result
}
