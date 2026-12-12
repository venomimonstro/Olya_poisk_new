package websearch
import("strconv";"strings";"context";"log";"database/sql";"sync/atomic";"time")
type DiscoveryProgress struct{Candidates,PublishedSites int64;Observed time.Time;Stale bool}
type CoverageSnapshot struct{Sites,Approved,Pages int64;Observed time.Time;Stale bool;Discovery *DiscoveryProgress}
type IndexCoverage struct{value atomic.Pointer[CoverageSnapshot]}
func(h *Handler)SetIndexCoverage(c *IndexCoverage){h.indexCoverage=c}
func(c *IndexCoverage)Get()*CoverageSnapshot{v:=c.value.Load();if v==nil{return nil};copy:=*v;copy.Stale=time.Since(v.Observed)>10*time.Minute;if copy.Discovery!=nil{d:=*copy.Discovery;d.Stale=time.Since(d.Observed)>15*time.Minute;copy.Discovery=&d};return &copy}
func(c *IndexCoverage)Run(ctx context.Context,db *sql.DB)error{
 tick:=time.NewTicker(2*time.Minute);defer tick.Stop()
 for{child,cancel:=context.WithTimeout(ctx,5*time.Second);v:=CoverageSnapshot{}
 err:=db.QueryRowContext(child,"SELECT sites,approved,pages FROM corpus.public_index_coverage()").Scan(&v.Sites,&v.Approved,&v.Pages);cancel()
 if err==nil{
 v.Observed=time.Now().UTC()
 child,stop:=context.WithTimeout(ctx,time.Second)
 var d DiscoveryProgress
 if e:=db.QueryRowContext(child,"SELECT candidates,published_sites,sampled_at FROM project.public_index_growth").Scan(&d.Candidates,&d.PublishedSites,&d.Observed);e==nil&&d.Candidates>=0&&d.PublishedSites>=0{v.Discovery=&d}else if prior:=c.value.Load();prior!=nil{v.Discovery=prior.Discovery}
 stop()
 c.value.Store(&v)
 }else if ctx.Err()==nil{log.Printf("index coverage refresh failed: %v",err)}
 select{case <-ctx.Done():return nil;case <-tick.C:}
 }
}

func formatCoverageCount(n int64)string{raw:=strconv.FormatInt(n,10);if n<0{return raw};var b strings.Builder;for i,r:=range raw{if i>0&&(len(raw)-i)%3==0{b.WriteRune('\u202f')};b.WriteRune(r)};return b.String()}
