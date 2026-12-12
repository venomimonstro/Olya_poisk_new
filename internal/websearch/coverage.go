package websearch
import("context";"log";"database/sql";"sync/atomic";"time")
type CoverageSnapshot struct{Sites,Approved,Pages int64;Observed time.Time;Stale bool}
type IndexCoverage struct{value atomic.Pointer[CoverageSnapshot]}
func(h *Handler)SetIndexCoverage(c *IndexCoverage){h.indexCoverage=c}
func(c *IndexCoverage)Get()*CoverageSnapshot{v:=c.value.Load();if v==nil{return nil};copy:=*v;copy.Stale=time.Since(v.Observed)>10*time.Minute;return &copy}
func(c *IndexCoverage)Run(ctx context.Context,db *sql.DB)error{
 tick:=time.NewTicker(2*time.Minute);defer tick.Stop()
 for{child,cancel:=context.WithTimeout(ctx,5*time.Second);v:=CoverageSnapshot{}
 err:=db.QueryRowContext(child,"SELECT sites,approved,pages FROM corpus.public_index_coverage()").Scan(&v.Sites,&v.Approved,&v.Pages);cancel()
 if err==nil{v.Observed=time.Now().UTC();c.value.Store(&v)}else if ctx.Err()==nil{log.Printf("index coverage refresh failed: %v",err)}
 select{case <-ctx.Done():return nil;case <-tick.C:}
 }
}
