package frontier

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/sitemap"
)

// The caller already holds the global capacity lock, exact origin lock and
// source revision/lease authorization. Count available slots once, preserve
// sampler order, exclude known hashes and manually denied/colliding URLs.
// No Bloom or approximate membership participates in this mutation.
const admitPagesBatchSQL = `
WITH candidates AS (
 SELECT value->>'url' AS url,sha256(convert_to(value->>'url','UTF8')) AS hash,ordinality AS pos,(value->>'priority')::integer AS priority
 FROM jsonb_array_elements($2::jsonb) WITH ORDINALITY
), unique_urls AS (
 SELECT DISTINCT ON (hash) url,hash,pos,priority FROM candidates ORDER BY hash,pos
), room AS (
 SELECT greatest(0,least(c.max_retained-(SELECT count(*) FROM crawl.jobs),
  o.discovery_limit-(SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id),
  c.max_pending-least(1000,c.max_pending/20)-(SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')),
  c.max_per_origin-(SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id AND state IN ('queued','leased')))) AS n
 FROM crawl.origins o CROSS JOIN crawl.capacity c WHERE o.id=$1 AND o.allowed AND o.index_approved AND c.singleton
)
INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at,sitemap_depth)
SELECT $1,u.url,u.hash,u.priority,clock_timestamp(),0 FROM unique_urls u
WHERE NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=$1 AND j.url_hash=u.hash)
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=$1 AND d.url_hash=u.hash AND (NOT d.allowed OR d.url<>u.url))
ORDER BY u.pos LIMIT coalesce((SELECT n FROM room),0)
ON CONFLICT(origin_id,url_hash) DO NOTHING
`
func admitPagesBatch(ctx context.Context,tx *sql.Tx,originID int64,origin string,urls []string)(int,error){return admitPagesBatchWithHints(ctx,tx,originID,origin,urls,nil)}
func admitPagesBatchWithHints(ctx context.Context,tx *sql.Tx,originID int64,origin string,urls []string,hints discovery.RouteHints)(int,error){
 if tx==nil||originID<1||len(urls)>sitemap.MaxPages{return 0,ErrLease}
 if len(urls)==0{return 0,nil}
 for _,u:=range urls{actual,e:=originOf(u);if e!=nil||actual!=origin||u==origin+"/robots.txt"{return 0,ErrLease}}
 type candidate struct{URL string `json:"url"`;Priority int `json:"priority"`}
 batch:=make([]candidate,0,len(urls));for _,u:=range urls{batch=append(batch,candidate{u,hints.Priority(u)})}
 raw,e:=json.Marshal(batch);if e!=nil||len(raw)>64<<10{return 0,ErrLease}
 result,e:=tx.ExecContext(ctx,admitPagesBatchSQL,originID,string(raw));if e!=nil{return 0,e}
 n,e:=result.RowsAffected();if e!=nil||n<0||n>int64(len(urls)){return 0,errors.New("invalid batch admission acknowledgment")}
 return int(n),nil
}
