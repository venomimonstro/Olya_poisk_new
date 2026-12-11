package frontier

import (
 "context"
 "time"
)

// Read exact hashes outside the global admission lock. The final transaction
// rechecks policy, lease, exact membership and all capacity constraints.
// A stale snapshot can only lose an admission opportunity, not bypass them.
const maxSitemapKnown=20000
func(s Store) sitemapKnown(ctx context.Context,originID int64)(map[[32]byte]bool,error){
 if s.DB==nil||originID<1{return nil,ErrLease}
 rows,e:=s.DB.QueryContext(ctx,`SELECT url_hash FROM (
 SELECT url_hash FROM crawl.jobs WHERE origin_id=$1
 UNION
 SELECT url_hash FROM corpus.documents WHERE origin_id=$1 AND NOT allowed
 ) known LIMIT $2`,originID,maxSitemapKnown+1)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make(map[[32]byte]bool)
 for rows.Next(){
  var raw []byte;if e=rows.Scan(&raw);e!=nil{return nil,e}
  if len(raw)!=32||len(out)>=maxSitemapKnown{return nil,ErrLease}
  var h [32]byte;copy(h[:],raw);out[h]=true
 }
 return out,rows.Err()
}

// Only a fully admitted batch with further eligible candidates earns an
// early revisit. If capacity is hit or no progress is made, normal refresh
// applies. Never alter the origin pacing or HTTP budget.
func progressiveSitemapDelay(more bool,inserted,offered int)time.Duration{
 if more&&inserted>0&&inserted==offered{return time.Hour}
 return 7*24*time.Hour
}
