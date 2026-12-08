package ingest

import(
 "bytes"
 "context"
 "database/sql"
 "errors"
 "net/http"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/archlab"
 "github.com/venomimonstro/Olya_poisk_new/internal/prediction"
)
type PredictionOptions struct{Mode prediction.Mode;Demand *prediction.Demand}
type predictionObservation struct{
 origin,kind string
 prior,revision,policy int64
 changed,conditional bool
 header http.Header
 template []byte
}
func cappedIncrement(v int)int{if v<1000000{return v+1};return v}
// Called exclusively inside the fenced completion transaction after the
// origin/job/document locks and successful revision/validator checks.
// No network I/O or independent commit. Bad/stale evidence cannot extend due_at.
func(s Store) predict(ctx context.Context,tx *sql.Tx,j Job,base time.Duration,o predictionObservation)(time.Duration,error){
 if !s.Prediction.Mode.Valid(){return 0,ErrRejected}
 if s.Prediction.Mode==prediction.Off{return base,nil}
 if !prediction.Class(o.kind)||o.revision<1||o.policy<1||len(o.template)!=0&&len(o.template)!=32{return 0,ErrRejected}
 var now time.Time
 if e:=tx.QueryRowContext(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return 0,e}
 var page prediction.Profile;var at time.Time;var prior,op,dp int64;var kind string;var full,conditional int
 var modified sql.NullTime
 e:=tx.QueryRowContext(ctx,`SELECT revision_id,origin_policy,document_policy,kind,observed_at,samples,hazard,full_count,conditional_count,modified_hint FROM crawl.page_prediction WHERE job_id=$1`,j.ID).Scan(&prior,&op,&dp,&kind,&at,&page.Samples,&page.Hazard,&full,&conditional,&modified)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return 0,e}
 same:=e==nil&&prior==o.prior&&o.prior>0&&op==j.OriginPolicyVersion&&dp==o.policy&&kind==o.kind&&page.Valid()&&now.After(at)&&now.Sub(at)<=prediction.TTL
 if !same{page=prediction.Profile{};at=time.Time{};full=0;conditional=0;modified=sql.NullTime{}}
 // Sub-day operator rechecks cannot multiply statistical weight. Keep the
 // previous estimate, but use the latest successful observation timestamp.
 gap:=now.Sub(at);sample:=same&&gap>=prediction.Day&&gap<=prediction.TTL
 if sample{page,e=page.Observe(gap,o.changed);if e!=nil{return 0,e}}
 if o.conditional{conditional=cappedIncrement(conditional)}else{full=cappedIncrement(full)}
 if hint,ok:=archlab.LastModifiedHint(o.header,now);ok&&!o.conditional{
  // Last-Modified is stored as a weak diagnostic; never confirms freshness.
  modified=sql.NullTime{Time:hint,Valid:true}
 }else if !o.conditional{modified=sql.NullTime{}}
 var group prediction.Profile;var groupAt time.Time;var groupPolicy int64;var template []byte;var templateJob sql.NullInt64;var matches int
 e=tx.QueryRowContext(ctx,`SELECT origin_policy,observed_at,samples,hazard,template_hash,template_job,template_matches FROM crawl.origin_prediction WHERE origin_id=$1 AND kind=$2`,j.OriginID,o.kind).Scan(&groupPolicy,&groupAt,&group.Samples,&group.Hazard,&template,&templateJob,&matches)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return 0,e}
 if e!=nil||groupPolicy!=j.OriginPolicyVersion||!group.Valid()||groupAt.After(now)||now.Sub(groupAt)>prediction.TTL{
  group=prediction.Profile{};template=nil;templateJob=sql.NullInt64{};matches=0
 }
 // Exact-origin fixed class aggregate; a hot page contributes at most one
 // comparison per day. Aggregate is a weak prior, never extends cold starts.
 if sample{group,e=group.Observe(gap,o.changed);if e!=nil{return 0,e}}
 if len(o.template)==32&&!o.conditional{
  if !bytes.Equal(template,o.template){template=append([]byte(nil),o.template...);matches=0;templateJob=sql.NullInt64{Int64:j.ID,Valid:true}
  }else if templateJob.Valid&&templateJob.Int64!=j.ID{if matches<64{matches++};templateJob=sql.NullInt64{Int64:j.ID,Valid:true}}
 }
 weight:=s.Prediction.Demand.Weight(o.origin,o.kind,now)
 proposed,e:=prediction.Recommend(base,page,group,o.kind,o.changed,weight);if e!=nil{return 0,e}
 _,e=tx.ExecContext(ctx,`INSERT INTO crawl.origin_prediction(origin_id,kind,origin_policy,observed_at,samples,hazard,template_hash,template_job,template_matches)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(origin_id,kind) DO UPDATE SET origin_policy=excluded.origin_policy,observed_at=excluded.observed_at,samples=excluded.samples,hazard=excluded.hazard,template_hash=excluded.template_hash,template_job=excluded.template_job,template_matches=excluded.template_matches`,j.OriginID,o.kind,j.OriginPolicyVersion,now,group.Samples,group.Hazard,template,templateJob,matches)
 if e!=nil{return 0,e}
 _,e=tx.ExecContext(ctx,`INSERT INTO crawl.page_prediction(job_id,revision_id,origin_policy,document_policy,kind,observed_at,samples,hazard,full_count,conditional_count,proposed_seconds,baseline_seconds,applied,modified_hint)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
 ON CONFLICT(job_id) DO UPDATE SET revision_id=excluded.revision_id,origin_policy=excluded.origin_policy,document_policy=excluded.document_policy,kind=excluded.kind,observed_at=excluded.observed_at,samples=excluded.samples,hazard=excluded.hazard,full_count=excluded.full_count,conditional_count=excluded.conditional_count,proposed_seconds=excluded.proposed_seconds,baseline_seconds=excluded.baseline_seconds,applied=excluded.applied,modified_hint=excluded.modified_hint`,j.ID,o.revision,j.OriginPolicyVersion,o.policy,o.kind,now,page.Samples,page.Hazard,full,conditional,int64(proposed/time.Second),int64(base/time.Second),s.Prediction.Mode==prediction.Apply,modified)
 if e!=nil{return 0,e}
 if s.Prediction.Mode==prediction.Apply{return proposed,nil};return base,nil
}
