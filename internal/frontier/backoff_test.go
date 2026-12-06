package frontier

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "database/sql/driver"
 "errors"
 "io"
 "strings"
 "testing"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
)

type cooldownDB struct{t *testing.T;mode string;steps,commits,rollbacks int}
type cooldownConn struct{*cooldownDB}
type cooldownDriver struct{}
func(cooldownDriver)Open(string)(driver.Conn,error){return nil,errors.New("connector only")}
func(d *cooldownDB)Driver()driver.Driver{return cooldownDriver{}}
func(d *cooldownDB)Connect(context.Context)(driver.Conn,error){return cooldownConn{d},nil}
func(c cooldownConn)Prepare(string)(driver.Stmt,error){return nil,errors.New("unexpected prepare")}
func(c cooldownConn)Close()error{return nil}
func(c cooldownConn)Begin()(driver.Tx,error){return c,nil}
func(c cooldownConn)BeginTx(context.Context,driver.TxOptions)(driver.Tx,error){return c,nil}
func(c cooldownConn)Commit()error{c.commits++;return nil}
func(c cooldownConn)Rollback()error{c.rollbacks++;return nil}
type cooldownRows struct{cols []string;values []driver.Value}
func(r *cooldownRows)Columns()[]string{return r.cols}
func(r *cooldownRows)Close()error{return nil}
func(r *cooldownRows)Next(out []driver.Value)error{if r.values==nil{return io.EOF};copy(out,r.values);r.values=nil;return nil}
func(c cooldownConn)ExecContext(_ context.Context,q string,_ []driver.NamedValue)(driver.Result,error){
 if q!="SET LOCAL lock_timeout='2s'"||c.steps!=0{c.t.Fatal("unexpected write",q)};c.steps++;return driver.RowsAffected(1),nil
}
func(c cooldownConn)QueryContext(_ context.Context,q string,args []driver.NamedValue)(driver.Rows,error){
 c.steps++;r:=&cooldownRows{}
 switch c.steps{
 case 2:
  if !strings.Contains(q,"FROM crawl.origins")||!strings.Contains(q,"FOR UPDATE"){c.t.Fatal(q)}
  r.cols=[]string{"origin","allowed","version"};r.values=[]driver.Value{"https://example.org",c.mode!="revoked",int64(4)}
  if c.mode=="deny permit"{r.cols=append(r.cols,"next");r.values=append(r.values,time.Now().Add(-time.Hour))}
  if c.mode=="policy changed"{r.values[2]=int64(5)}
 case 3:
  if !strings.Contains(q,"lease_token=$4::uuid")||!strings.Contains(q,"sitemap_depth=$7")||!strings.Contains(q,"FOR UPDATE"){c.t.Fatal(q)}
  if c.mode=="deny permit"{r.cols=[]string{"until","robots","page"};r.values=[]driver.Value{time.Now().Add(30*time.Second),true,false};return r,nil}
  if !strings.Contains(q,"AND robots_permitted")||!strings.Contains(q,"lease_until>clock_timestamp()")||len(args)!=8||args[7].Value!="page"{c.t.Fatal(q,args)}
  r.cols=[]string{"id"};if c.mode!="stale lease"{r.values=[]driver.Value{int64(1)}}
 case 4:
  if c.mode=="deny permit"{
   hash:=sha256.Sum256([]byte("https://example.org/page"))
   if !strings.Contains(q,"FROM corpus.documents")||!strings.Contains(q,"FOR SHARE")||len(args)!=2||string(args[1].Value.([]byte))!=string(hash[:]){c.t.Fatal(q,args)}
   r.cols=[]string{"url","allowed"};r.values=[]driver.Value{"https://example.org/page",false};return r,nil
  }
  if !strings.Contains(q,"next_allowed_at=greatest")||!strings.Contains(q,"lease_until>clock_timestamp()")||len(args)!=3||args[1].Value!=int64(601){c.t.Fatal(q,args)}
  r.cols=[]string{"id"};if c.mode!="expired at write"{r.values=[]driver.Value{int64(2)}}
 default:c.t.Fatal("unexpected query",q)
 }
 return r,nil
}
func cooldownLease()crawlrun.Lease{return crawlrun.Lease{ID:1,OriginID:2,Generation:3,PolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/page"}}
func TestDeferOriginFence(t *testing.T){
 for _,tc:=range []struct{mode string;steps int;success bool}{{"success",4,true},{"revoked",2,false},{"policy changed",2,false},{"stale lease",3,false},{"expired at write",4,false},{"invalid delay",0,false}}{t.Run(tc.mode,func(t *testing.T){
  d:=&cooldownDB{t:t,mode:tc.mode};db:=sql.OpenDB(d);defer db.Close()
  delay:=10*time.Minute+time.Millisecond;if tc.mode=="invalid delay"{delay=time.Second}
  e:=(Store{DB:db}).DeferOrigin(context.Background(),cooldownLease(),crawlrun.Page,delay)
  if (e==nil)!=tc.success||d.steps!=tc.steps{t.Fatal(e,d.steps)}
  if tc.success{if d.commits!=1||d.rollbacks!=0{t.Fatal(d)}}else if !errors.Is(e,ErrLease)||d.commits!=0||tc.steps>0&&d.rollbacks!=1{t.Fatal(e,d)}
 })}
}
func TestDeniedPermitBeforeBudget(t *testing.T){
 d:=&cooldownDB{t:t,mode:"deny permit"};db:=sql.OpenDB(d);defer db.Close();l:=cooldownLease()
 e:=(Store{DB:db}).Reserve(context.Background(),l,crawlrun.Page,l.URL)
 if !errors.Is(e,ErrLease)||d.steps!=4||d.commits!=0||d.rollbacks!=1{t.Fatal(e,d)}
}
