package webmaster

import(
 "context"
 "database/sql"
 "errors"
 "math"
 "strconv"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
type SiteRank struct{Authority,Confidence float64;Inlinks int;ObservedAt time.Time;Active bool}
func(r SiteRank) Score()string{return fmtScore(r.Authority*100)}
func(r SiteRank) ConfidenceLabel()string{return fmtScore(r.Confidence*100)}
func fmtScore(x float64)string{return strconv.FormatFloat(x,'f',1,64)}
type CoverageDay struct{Day string;ObservedAt time.Time;Known,Pending,Failed,Documents,Published int64}
type SiteIntelligence struct{Rank *SiteRank;Days []CoverageDay}
func(s Store) SiteIntelligence(ctx context.Context,session,project,property string,days int)(SiteIntelligence,error){
 var out SiteIntelligence
 digest,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property)||(days!=7&&days!=30&&days!=90){return out,ErrProof}
 var r SiteRank
 e=s.DB.QueryRowContext(ctx,"SELECT authority,confidence,inlinks,observed_at,active FROM workspace.site_rank_report($1,$2::uuid,$3::uuid)",digest[:],project,property).Scan(&r.Authority,&r.Confidence,&r.Inlinks,&r.ObservedAt,&r.Active)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return out,e}
 if e==nil{
  if math.IsNaN(r.Authority)||math.IsNaN(r.Confidence)||r.Authority<0||r.Authority>1||r.Confidence<0||r.Confidence>1||math.Abs(r.Authority-.5)>r.Confidence/2+1e-12||r.Inlinks<0||r.Inlinks>100000||r.ObservedAt.IsZero(){return out,ErrProof};out.Rank=&r
 }
 rows,e:=s.DB.QueryContext(ctx,"SELECT to_char(day,'YYYY-MM-DD'),observed_at,known,pending,failed,documents,published FROM workspace.coverage_history($1,$2::uuid,$3::uuid,$4)",digest[:],project,property,days)
 if e!=nil{return SiteIntelligence{},e};defer rows.Close()
 last:=""
 for rows.Next(){
  var d CoverageDay
  if e=rows.Scan(&d.Day,&d.ObservedAt,&d.Known,&d.Pending,&d.Failed,&d.Documents,&d.Published);e!=nil{return SiteIntelligence{},e}
  if _,e=time.Parse("2006-01-02",d.Day);e!=nil||d.Day<=last||d.ObservedAt.IsZero()||d.Known<0||d.Pending<0||d.Failed<0||d.Pending>d.Known-d.Failed||d.Documents<0||d.Published<0||d.Published>d.Documents||len(out.Days)>=days{return SiteIntelligence{},ErrProof}
  last=d.Day;out.Days=append(out.Days,d)
 }
 if e=rows.Err();e!=nil{return SiteIntelligence{},e};return out,nil
}
