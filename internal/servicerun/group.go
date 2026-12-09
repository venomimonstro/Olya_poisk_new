package servicerun

import (
 "context"
 "errors"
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
