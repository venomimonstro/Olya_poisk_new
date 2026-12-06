package metrics

import (
 "context"
 "database/sql"
 "errors"
)

// Pruner belongs to a dedicated maintenance role with DELETE/SELECT grants.
// Each call removes bounded batches. Never run VACUUM FULL automatically.
type Pruner struct{DB *sql.DB}
func(p Pruner) Step(ctx context.Context)(bool,error){
 if p.DB==nil{return false,errors.New("metrics retention unavailable")}
 raw,e:=p.DB.ExecContext(ctx,`WITH expired AS (
 SELECT counter_id,event_id FROM analytics.events WHERE received_at<clock_timestamp()-interval '14 days'
 ORDER BY received_at,counter_id,event_id LIMIT 500 FOR UPDATE SKIP LOCKED)
 DELETE FROM analytics.events e USING expired x WHERE e.counter_id=x.counter_id AND e.event_id=x.event_id`)
 if e!=nil{return false,e}
 a,e:=raw.RowsAffected();if e!=nil{return false,e}
 agg,e:=p.DB.ExecContext(ctx,`WITH expired AS (
 SELECT counter_id,day,kind,key FROM analytics.daily WHERE day<(clock_timestamp() AT TIME ZONE 'UTC')::date-interval '12 months'
 ORDER BY day,counter_id,kind,key LIMIT 500 FOR UPDATE SKIP LOCKED)
 DELETE FROM analytics.daily d USING expired x WHERE d.counter_id=x.counter_id AND d.day=x.day AND d.kind=x.kind AND d.key=x.key`)
 if e!=nil{return a>0,e}
 b,e:=agg.RowsAffected();return a+b>0,e
}
