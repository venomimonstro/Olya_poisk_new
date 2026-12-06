package webmaster

import (
 "context"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
type Coverage struct {
 Registered,Approved bool
 Known,Queued,Leased,Done,Failed,Documents,Published,Hidden,Paused int64
 LastChecked *time.Time
}
type Day struct {Date string;Pageviews,Goals int64}
type Report struct {Coverage Coverage;Days []Day;Pageviews,Goals int64}
func(s Store) Report(ctx context.Context,session,project,property string,days int)(Report,error){
 var out Report
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property)||(days!=7&&days!=30&&days!=90){return out,ErrProof}
 c:=&out.Coverage
 e=s.DB.QueryRowContext(ctx,"SELECT * FROM workspace.coverage_report_v2($1,$2::uuid,$3::uuid)",digest[:],project,property).Scan(&c.Registered,&c.Approved,&c.Known,&c.Queued,&c.Leased,&c.Done,&c.Failed,&c.Documents,&c.Published,&c.Hidden,&c.LastChecked,&c.Paused)
 if e!=nil{return Report{},e}
 if c.Known<0||c.Queued<0||c.Leased<0||c.Done<0||c.Failed<0||c.Paused<0||c.Known!=c.Queued+c.Leased+c.Done+c.Failed+c.Paused{return Report{},ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT to_char(day,'YYYY-MM-DD'),pageviews,goals FROM workspace.metrics_report($1,$2::uuid,$3::uuid,$4)",digest[:],project,property,days)
 if e!=nil{return Report{},e};defer rows.Close()
 for rows.Next(){
  var d Day
  if e=rows.Scan(&d.Date,&d.Pageviews,&d.Goals);e!=nil{return Report{},e}
  if d.Pageviews<0||d.Goals<0||len(out.Days)>=days{return Report{},ErrProof}
  out.Days=append(out.Days,d);out.Pageviews+=d.Pageviews;out.Goals+=d.Goals
 }
 if e=rows.Err();e!=nil{return Report{},e}
 if len(out.Days)!=days{return Report{},ErrProof}
 return out,nil
}
