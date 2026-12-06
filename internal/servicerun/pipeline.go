package servicerun

import(
 "context"
 "errors"
 "time"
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

type DataLoops struct{Recover,Refresh,Index *Loop}
func NewDataLoops(f Frontier,w Writer)(DataLoops,error){
 if f==nil||w==nil{return DataLoops{},errors.New("missing data service")}
 recover,e:=NewLoop(Config{100*time.Millisecond,5*time.Second,5*time.Second,30*time.Second},func(c context.Context)(bool,error){n,e:=f.Recover(c);return n>0,e});if e!=nil{return DataLoops{},e}
 refresh,e:=NewLoop(Config{100*time.Millisecond,2*time.Second,5*time.Second,30*time.Second},f.RequeueDue);if e!=nil{return DataLoops{},e}
 index,e:=NewLoop(Config{25*time.Millisecond,time.Second,10*time.Second,30*time.Second},w.Step);if e!=nil{return DataLoops{},e}
 return DataLoops{recover,refresh,index},nil
}
func NewPublicationLoop(p Publication)(*Loop,error){
 if p==nil{return nil,errors.New("missing publication service")}
 return NewLoop(Config{2*time.Second,2*time.Second,10*time.Second,10*time.Second},func(c context.Context)(bool,error){return false,p.Step(c)})
}
