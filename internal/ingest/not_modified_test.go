package ingest

import (
 "context"
 "database/sql"
 "database/sql/driver"
 "errors"
 "io"
 "net/http"
 "strings"
 "testing"
)

type etagDB struct{t *testing.T;mode string;steps,commits,rollbacks int}
type etagConn struct{*etagDB}
type etagDriver struct{}
func(etagDriver)Open(string)(driver.Conn,error){return nil,errors.New("connector only")}
func(d *etagDB)Connect(context.Context)(driver.Conn,error){return etagConn{d},nil}
func(d *etagDB)Driver()driver.Driver{return etagDriver{}}
func(c etagConn)Prepare(string)(driver.Stmt,error){return nil,errors.New("unexpected prepare")}
func(c etagConn)Close()error{return nil}
func(c etagConn)Begin()(driver.Tx,error){return c,nil}
func(c etagConn)BeginTx(context.Context,driver.TxOptions)(driver.Tx,error){return c,nil}
func(c etagConn)Commit()error{c.commits++;return nil}
func(c etagConn)Rollback()error{c.rollbacks++;return nil}
type etagRows struct{cols []string;values []driver.Value}
func(r *etagRows)Columns()[]string{return r.cols}
func(r *etagRows)Close()error{return nil}
func(r *etagRows)Next(out []driver.Value)error{if r.values==nil{return io.EOF};copy(out,r.values);r.values=nil;return nil}
func(c etagConn)QueryContext(_ context.Context,q string,args []driver.NamedValue)(driver.Rows,error){
 c.steps++;r:=&etagRows{}
 switch c.steps{
 case 1:
  if !strings.Contains(q,"FROM crawl.origins")||!strings.Contains(q,"FOR UPDATE"){c.t.Fatal(q)}
  r.cols=[]string{"origin","allowed","policy_version"};r.values=[]driver.Value{"https://example.org",c.mode!="revoked",int64(4)}
 case 2:
  if !strings.Contains(q,"etag_v1=$7")||!strings.Contains(q,"robots_permitted AND page_permitted")||args[6].Value!=`"v1"`{c.t.Fatal(q,args)}
  r.cols=[]string{"revision","refresh"};if c.mode!="stale job"{r.values=[]driver.Value{int64(12),int64(86400)}}
 case 3:
  if !strings.Contains(q,"d.published_revision_id=r.id")||!strings.Contains(q,"NOT d.crawl_hidden")||!strings.Contains(q,"r.policy_version=d.policy_version"){c.t.Fatal(q)}
  r.cols=[]string{"id"};if c.mode!="stale revision"{r.values=[]driver.Value{int64(11)}}
 case 5:
  if !strings.Contains(q,"etag_full_at+interval '30 days'")||strings.Contains(q,"etag_full_at=")||!strings.Contains(q,"lease_until>clock_timestamp()"){c.t.Fatal(q)}
  r.cols=[]string{"id"};if c.mode!="expired at completion"{r.values=[]driver.Value{int64(1)}}
 default:c.t.Fatal("unexpected query",q)
 };return r,nil
}
func(c etagConn)ExecContext(_ context.Context,q string,_ []driver.NamedValue)(driver.Result,error){
 c.steps++;if c.steps!=4||q!="UPDATE corpus.documents SET last_checked_at=clock_timestamp() WHERE id=$1"{c.t.Fatal("unexpected write",q)};return driver.RowsAffected(1),nil
}
func TestNotModifiedTransaction(t *testing.T){
 for _,tc:=range []struct{mode string;steps int;success bool}{{"success",5,true},{"revoked",1,false},{"stale job",2,false},{"stale revision",3,false},{"expired at completion",5,false},{"bad tag",0,false},{"robots header",0,false}}{t.Run(tc.mode,func(t *testing.T){
  d:=&etagDB{t:t,mode:tc.mode};db:=sql.OpenDB(d);defer db.Close()
  j:=Job{ID:1,OriginID:2,Generation:3,OriginPolicyVersion:4,Token:"12345678-1234-1234-1234-123456789abc",URL:"https://example.org/"}
  h:=make(http.Header);h.Set("ETag",`"v1"`);if tc.mode=="bad tag"{h.Set("ETag",`"v2"`)};if tc.mode=="robots header"{h.Set("X-Robots-Tag","index")}
  e:=(Store{DB:db}).ConfirmNotModified(context.Background(),j,`"v1"`,h)
  if (e==nil)!=tc.success||d.steps!=tc.steps{t.Fatal(e,d.steps)}
  if tc.success{if d.commits!=1||d.rollbacks!=0{t.Fatal(d)}}else{if !errors.Is(e,ErrRejected)||d.commits!=0||d.rollbacks!=boolInt(tc.steps>0){t.Fatal(e,d)}}
 })}
}
func boolInt(v bool)int{if v{return 1};return 0}
