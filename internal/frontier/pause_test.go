package frontier

import (
 "context"
 "database/sql"
 "database/sql/driver"
 "errors"
 "strings"
 "testing"
)

type pauseDB struct{t *testing.T;mode string;step,commits,rollbacks int}
type pauseConn struct{*pauseDB}
func(d *pauseDB)Connect(context.Context)(driver.Conn,error){return pauseConn{d},nil}
func(d *pauseDB)Driver()driver.Driver{return cooldownDriver{}}
func(c pauseConn)Prepare(string)(driver.Stmt,error){return nil,errors.New("unexpected prepare")}
func(c pauseConn)Close()error{return nil}
func(c pauseConn)Begin()(driver.Tx,error){return c,nil}
func(c pauseConn)BeginTx(context.Context,driver.TxOptions)(driver.Tx,error){return c,nil}
func(c pauseConn)Commit()error{c.commits++;return nil}
func(c pauseConn)Rollback()error{c.rollbacks++;return nil}
func(c pauseConn)ExecContext(_ context.Context,q string,args []driver.NamedValue)(driver.Result,error){
 c.step++
 if c.step==1&&q=="SET LOCAL lock_timeout='2s'"{return driver.RowsAffected(0),nil}
 if c.step!=3||!strings.Contains(q,"state='paused'")||!strings.Contains(q,"j.state='queued'")||!strings.Contains(q,"LIMIT 100 FOR UPDATE OF j SKIP LOCKED")||!strings.Contains(q,"etag_revision_id=NULL")||len(args)!=2||args[0].Value!=int64(2)||args[1].Value!=(c.mode=="document"){c.t.Fatal(q,args,c.step)}
 if c.mode=="write error"{return nil,errors.New("write failed")};return driver.RowsAffected(3),nil
}
func(c pauseConn)QueryContext(_ context.Context,q string,args []driver.NamedValue)(driver.Rows,error){
 c.step++;r:=&cooldownRows{}
 if strings.HasPrefix(c.mode,"pause")||c.mode=="document"||c.mode=="write error"{
  if c.step!=2||!strings.Contains(q,"j.state='queued'")||!strings.Contains(q,"FOR UPDATE OF o SKIP LOCKED")||!strings.Contains(q,"NOT d.allowed OR d.url<>j.url"){c.t.Fatal(q,c.step)}
  r.cols=[]string{"id","allowed"};if c.mode!="pause empty"{r.values=[]driver.Value{int64(2),c.mode=="document"}};return r,nil
 }
 switch c.step{
 case 2:
  if q!=AdmissionLockSQL{c.t.Fatal(q)};r.cols=[]string{"singleton"};r.values=[]driver.Value{true}
 case 3:
  if !strings.Contains(q,"max_pending,max_per_origin"){c.t.Fatal(q)};r.cols=[]string{"global","per"};r.values=[]driver.Value{int64(10),int64(3)}
 case 4:
  if !strings.Contains(q,"state IN ('queued','leased')"){c.t.Fatal(q)};r.cols=[]string{"pending"};n:=int64(9);if c.mode=="full"{n=10};r.values=[]driver.Value{n}
 case 5:
  if !strings.Contains(q,"o.allowed AND o.index_approved")||!strings.Contains(q,"j.state='paused' AND j.attempts<5")||!strings.Contains(q,"d.allowed AND d.url=j.url")||!strings.Contains(q,"<$1")||args[0].Value!=int64(3){c.t.Fatal(q,args)}
  r.cols=[]string{"id"};if c.mode!="blocked"{r.values=[]driver.Value{int64(2)}}
 case 6:
  if !strings.Contains(q,"CASE WHEN j.state='paused' THEN j.attempts ELSE 0 END")||!strings.Contains(q,"d.allowed AND d.url=j.url")||!strings.Contains(q,"j.attempts<5")||args[0].Value!=int64(2){c.t.Fatal(q,args)}
  r.cols=[]string{"id"};if c.mode!="changed"{r.values=[]driver.Value{int64(1)}}
 default:c.t.Fatal("unexpected query",q,c.step)
 };return r,nil
}
func TestPauseBlocked(t *testing.T){
 for _,tc:=range []struct{mode string;n int64;steps,commits,rollbacks int;fail bool}{{"pause origin",3,3,1,0,false},{"document",3,3,1,0,false},{"pause empty",0,2,0,1,false},{"write error",0,3,0,1,true}}{t.Run(tc.mode,func(t *testing.T){
  d:=&pauseDB{t:t,mode:tc.mode};db:=sql.OpenDB(d);defer db.Close()
  n,e:=(Store{DB:db}).PauseBlocked(context.Background());if n!=tc.n||(e!=nil)!=tc.fail||d.step!=tc.steps||d.commits!=tc.commits||d.rollbacks!=tc.rollbacks{t.Fatal(n,e,d)}
 })}
}
func TestResumeCapacity(t *testing.T){
 for _,tc:=range []struct{mode string;steps int;worked bool}{{"resume",6,true},{"full",4,false},{"blocked",5,false},{"changed",6,false}}{t.Run(tc.mode,func(t *testing.T){
  d:=&pauseDB{t:t,mode:tc.mode};db:=sql.OpenDB(d);defer db.Close()
  worked,e:=(Store{DB:db}).RequeueDue(context.Background());if e!=nil||worked!=tc.worked||d.step!=tc.steps||tc.worked&&(d.commits!=1||d.rollbacks!=0)||!tc.worked&&(d.commits!=0||d.rollbacks!=1){t.Fatal(worked,e,d)}
 })}
}
