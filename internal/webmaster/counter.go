package webmaster

import (
 "context"
 "regexp"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
var metricKey=regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
type MetricKey struct{Kind,Key string;Active bool}
type Counter struct{ID string;Active bool;Keys []MetricKey}
func(s Store) CreateCounter(ctx context.Context,session,project,property string)(string,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return "",ErrProof}
 id,e:=identity.RandomID();if e!=nil{return "",e}
 var actual string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.create_counter($1,$2::uuid,$3::uuid,$4)",digest[:],project,property,id).Scan(&actual)
 return actual,e
}
func(s Store) RegisterMetricKey(ctx context.Context,session,project,property,kind,key string)error{
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property)||(kind!="pageview"&&kind!="goal")||!metricKey.MatchString(key){return ErrProof}
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.register_metric_key($1,$2::uuid,$3::uuid,$4,$5)",digest[:],project,property,kind,key)
 return e
}
func(s Store) CounterConfig(ctx context.Context,session,project,property string)(*Counter,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT * FROM workspace.counter_config($1,$2::uuid,$3::uuid)",digest[:],project,property)
 if e!=nil{return nil,e};defer rows.Close()
 var out *Counter
 for rows.Next(){
  var id string;var active bool;var k MetricKey
  if e=rows.Scan(&id,&active,&k.Kind,&k.Key,&k.Active);e!=nil{return nil,e}
  if out==nil{out=&Counter{ID:id,Active:active}}
  if id!=out.ID||active!=out.Active||len(out.Keys)>=32{return nil,ErrProof}
  out.Keys=append(out.Keys,k)
 }
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
