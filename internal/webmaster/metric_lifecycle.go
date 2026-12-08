package webmaster

import (
 "context"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type MetricTotal struct {
 Kind, Key string
 Active bool
 Events int64
}

func (s Store) SetMetricState(ctx context.Context, session, project, property, kind, key string, active bool) error {
 digest, e := identity.SessionDigest(session)
 if e != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) ||
  !((kind == "" && key == "") || ((kind == "pageview" || kind == "goal") && metricKey.MatchString(key))) {
  return ErrProof
 }
 _, e = s.DB.ExecContext(ctx, "SELECT workspace.set_metric_state($1,$2::uuid,$3::uuid,$4,$5,$6)",digest[:],project,property,kind,key,active)
 return e
}

func (s Store) MetricKeyReport(ctx context.Context, session, project, property string, days int) ([]MetricTotal,error) {
 digest,e := identity.SessionDigest(session)
 if e != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) || (days!=7 && days!=30 && days!=90) { return nil,ErrProof }
 rows,e := s.DB.QueryContext(ctx,"SELECT kind,key,active,events FROM workspace.metric_key_report($1,$2::uuid,$3::uuid,$4)",digest[:],project,property,days)
 if e!=nil { return nil,e }; defer rows.Close()
 out:=make([]MetricTotal,0,32); seen:=map[string]bool{}
 for rows.Next() {
  var r MetricTotal
  if e=rows.Scan(&r.Kind,&r.Key,&r.Active,&r.Events);e!=nil{return nil,e}
  id:=r.Kind+"/"+r.Key
  if len(out)>=32 || seen[id] || (r.Kind!="pageview" && r.Kind!="goal") || !metricKey.MatchString(r.Key) || r.Events<0 {return nil,ErrProof}
  seen[id]=true; out=append(out,r)
 }
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
