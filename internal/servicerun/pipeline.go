package servicerun

import(
 "context"
 "errors"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/governor"
)

// These interfaces match the real PostgreSQL frontier, index writer and
// publication synchronizer. Keep the data and search roles in separate
// processes; neither of these loops is run in the untrusted crawler.
type Frontier interface{
 Recover(context.Context)(int64,error)
 RequeueDue(context.Context)(bool,error)
}
type Writer interface{Step(context.Context)(bool,error)}
type Publication interface{Step(context.Context)error}

type DataLoops struct{Recover,Refresh,Index *Loop; Governor *governor.Controller}
func NewDataLoops(f Frontier,w Writer)(DataLoops,error){
 return NewDataLoopsGoverned(f,w,nil)
}
func NewDataLoopsGoverned(f Frontier,w Writer,g *governor.Controller)(DataLoops,error){
 if f==nil||w==nil{return DataLoops{},errors.New("missing data service")}
 recover,e:=NewLoop(Config{100*time.Millisecond,5*time.Second,5*time.Second,30*time.Second},func(c context.Context)(bool,error){n,e:=f.Recover(c);return n>0,e});if e!=nil{return DataLoops{},e}
 step:=Step(f.RequeueDue);if g!=nil{step=governed(step,g)}
 refresh,e:=NewLoop(Config{100*time.Millisecond,2*time.Second,5*time.Second,30*time.Second},step);if e!=nil{return DataLoops{},e}
 index,e:=NewLoop(Config{25*time.Millisecond,time.Second,10*time.Second,30*time.Second},w.Step);if e!=nil{return DataLoops{},e}
 return DataLoops{Recover:recover,Refresh:refresh,Index:index,Governor:g},nil
}
func NewPublicationLoop(p Publication)(*Loop,error){
 if p==nil{return nil,errors.New("missing publication service")}
 return NewLoop(Config{2*time.Second,2*time.Second,10*time.Second,10*time.Second},func(c context.Context)(bool,error){return false,p.Step(c)})
}

func governed(step Step,g *governor.Controller)Step{return func(ctx context.Context)(bool,error){if e:=ctx.Err();e!=nil{return false,e};release,ok:=g.TryStart();if !ok{return false,nil};defer release();return step(ctx)}}
