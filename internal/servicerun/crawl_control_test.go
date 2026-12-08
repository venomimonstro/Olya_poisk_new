package servicerun
import("context";"errors";"testing";"time")
func TestAdaptiveClaimBounds(t *testing.T){
 c:=newCrawlControl(4)
 if e:=c.acquire(context.Background());e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 if e:=c.acquire(ctx);!errors.Is(e,context.Canceled){t.Fatal(e)}
 c.release(true,nil,time.Millisecond)
 for i:=0;i<23;i++{if e:=c.acquire(context.Background());e!=nil{t.Fatal(e)};c.release(true,nil,time.Millisecond)}
 if c.limit!=4{t.Fatal(c.limit)}
 for i:=0;i<2;i++{if e:=c.acquire(context.Background());e!=nil{t.Fatal(e)};c.release(true,errors.New("failed"),time.Millisecond)}
 if c.limit!=2{t.Fatal(c.limit)}
 for i:=0;i<4;i++{if e:=c.acquire(context.Background());e!=nil{t.Fatal(e)};c.release(false,nil,time.Millisecond)}
 if c.limit!=1||c.active!=0{t.Fatal(c.limit,c.active)}
}
