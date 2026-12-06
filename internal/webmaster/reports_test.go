package webmaster

import (
 "context"
 "database/sql"
 "database/sql/driver"
 "errors"
 "io"
 "strings"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

const reportProject="11111111-1111-4111-8111-111111111111"
const reportProperty="22222222-2222-4222-8222-222222222222"

type queryStub func(string,[]driver.NamedValue)(driver.Rows,error)
type reportConnector struct{q queryStub}
func(c reportConnector)Connect(context.Context)(driver.Conn,error){return reportConn{c.q},nil}
func(c reportConnector)Driver()driver.Driver{return reportDriver{}}
type reportDriver struct{}
func(reportDriver)Open(string)(driver.Conn,error){return nil,errors.New("connector required")}
type reportConn struct{q queryStub}
func(reportConn)Prepare(string)(driver.Stmt,error){return nil,errors.New("not supported")}
func(reportConn)Close()error{return nil}
func(reportConn)Begin()(driver.Tx,error){return nil,errors.New("not supported")}
func(c reportConn)QueryContext(_ context.Context,q string,args []driver.NamedValue)(driver.Rows,error){return c.q(q,args)}
type reportRows struct{columns []string;values [][]driver.Value;at int}
func(r *reportRows)Columns()[]string{return r.columns}
func(r *reportRows)Close()error{return nil}
func(r *reportRows)Next(out []driver.Value)error{
 if r.at>=len(r.values){return io.EOF};copy(out,r.values[r.at]);r.at++;return nil
}
func TestReportAdapter(t *testing.T){
 session,digest,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 calls:=0;invalid:=false
 db:=sql.OpenDB(reportConnector{func(q string,args []driver.NamedValue)(driver.Rows,error){
  calls++
  if len(args)<3||string(args[0].Value.([]byte))!=string(digest[:])||args[1].Value!=reportProject||args[2].Value!=reportProperty{t.Fatal("wrong report scope")}
  switch{
  case strings.Contains(q,"workspace.coverage_report_v2"):
   known:=int64(15);if invalid{known=12}
   return &reportRows{columns:[]string{"registered","approved","known","queued","leased","done","failed","documents","published","hidden","checked","paused"},values:[][]driver.Value{{true,true,known,int64(2),int64(1),int64(8),int64(1),int64(8),int64(6),int64(1),nil,int64(3)}}},nil
  case strings.Contains(q,"workspace.metrics_report"):
   if len(args)!=4||args[3].Value!=int64(7){t.Fatal("wrong period")}
   r:=&reportRows{columns:[]string{"day","pageviews","goals"}}
   for _,d:=range []string{"2026-12-01","2026-12-02","2026-12-03","2026-12-04","2026-12-05","2026-12-06","2026-12-07"}{r.values=append(r.values,[]driver.Value{d,int64(3),int64(1)})}
   return r,nil
  default:return nil,errors.New("unexpected SQL")
  }
 }});defer db.Close()
 s:=Store{DB:db}
 got,e:=s.Report(context.Background(),session,reportProject,reportProperty,7)
 if e!=nil||got.Coverage.Published!=6||got.Coverage.Paused!=3||got.Coverage.Known!=15||got.Pageviews!=21||got.Goals!=7||len(got.Days)!=7||calls!=2{t.Fatal(got,e,calls)}
 if _,e=s.Report(context.Background(),session,reportProject,reportProperty,365);e==nil||calls!=2{t.Fatal("invalid period reached DB")}
 if _,e=s.Report(context.Background(),"invalid",reportProject,reportProperty,7);e==nil||calls!=2{t.Fatal("invalid session reached DB")}
 invalid=true
 if _,e=s.Report(context.Background(),session,reportProject,reportProperty,7);!errors.Is(e,ErrProof)||calls!=3{t.Fatal("inconsistent coverage accepted",e,calls)}
}
func TestCounterAdapter(t *testing.T){
 session,digest,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 calls:=0
 id:=strings.Repeat("a",32)
 db:=sql.OpenDB(reportConnector{func(q string,args []driver.NamedValue)(driver.Rows,error){
  calls++
  if !strings.Contains(q,"workspace.counter_config")||len(args)!=3||string(args[0].Value.([]byte))!=string(digest[:])||args[1].Value!=reportProject||args[2].Value!=reportProperty{t.Fatal("wrong config scope")}
  return &reportRows{columns:[]string{"counter_id","active","kind","key","key_active"},values:[][]driver.Value{{id,true,"pageview","home",true},{id,true,"goal","lead",false}}},nil
 }});defer db.Close()
 s:=Store{DB:db};got,e:=s.CounterConfig(context.Background(),session,reportProject,reportProperty)
 if e!=nil||got==nil||got.ID!=id||!got.Active||len(got.Keys)!=2||got.Keys[1].Active||calls!=1{t.Fatal(got,e,calls)}
 if e=s.RegisterMetricKey(context.Background(),session,reportProject,reportProperty,"goal","person@example.org");e==nil||calls!=1{t.Fatal("invalid key accepted")}
 if _,e=s.CreateCounter(context.Background(),session,reportProject,"invalid");e==nil||calls!=1{t.Fatal("invalid property accepted")}
}
