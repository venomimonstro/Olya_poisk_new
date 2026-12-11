package frontier

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "errors"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/sitemap"
)

// Discover accepts links only from a successfully committed, still current
// source revision. Best effort after commit: lost discovery never rolls back
// indexed content. All insertions share the existing admission capacity lock.
func(s Store) Discover(ctx context.Context,l crawlrun.Lease,documentID,revisionID int64,links,maps []string)(int,error){
 if s.DB==nil||documentID<=0||revisionID<=0||l.SitemapDepth!=0{return 0,ErrLease}
 origin,e:=originOf(l.URL);if e!=nil{return 0,e}
 if _,e=validTarget(l,crawlrun.Page,l.URL);e!=nil{return 0,e}
 eligible:=discovery.Eligible(l.URL,links);roots:=sitemap.RootCandidates(l.URL,maps);if len(eligible)+len(roots)==0{return 0,nil}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return 0,e}
 var singleton bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&singleton);e!=nil{return 0,e}
 var allowed bool;var cap int
 e=tx.QueryRowContext(ctx,"SELECT allowed AND index_approved AND origin=$2 AND policy_version=$3,discovery_limit FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID,origin,l.PolicyVersion).Scan(&allowed,&cap)
 if e!=nil{return 0,e};if !allowed{return 0,ErrLease}
 var ok bool
 e=tx.QueryRowContext(ctx,`SELECT EXISTS(SELECT 1 FROM crawl.jobs j JOIN corpus.documents d ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE j.id=$1 AND j.generation=$2 AND j.origin_id=$3 AND j.url=$4 AND j.sitemap_depth=0 AND j.state='done' AND j.policy_version=$5 AND d.id=$6 AND d.url=j.url AND d.allowed AND NOT d.crawl_hidden AND r.id=$7 AND r.policy_version=d.policy_version AND r.origin_policy_version=$5)`,l.ID,l.Generation,l.OriginID,l.URL,l.PolicyVersion,documentID,revisionID).Scan(&ok)
 if e!=nil{return 0,e};if !ok{return 0,ErrLease}
 known,e:=knownLinks(ctx,tx,l.OriginID,eligible);if e!=nil{return 0,e}
 var hints discovery.RouteHints
 if len(known)<len(eligible){hints,e=routeHints(ctx,tx,l.OriginID,l.PolicyVersion);if e!=nil{return 0,e}}
 urls:=discovery.SelectAdaptive(l.URL,eligible,known,hints)
 inserted:=0
 if s.BatchDiscovery{inserted,e=admitPagesBatchWithHints(ctx,tx,l.OriginID,origin,urls,hints);if e!=nil{return 0,e}}else{
 var retained int
 if e=tx.QueryRowContext(ctx,"SELECT count(*) FROM crawl.jobs WHERE origin_id=$1",l.OriginID).Scan(&retained);e!=nil{return 0,e}
 for _,u:=range urls{
  if retained+inserted>=cap{break}
  hash:=sha256.Sum256([]byte(u));var id int64
  e=tx.QueryRowContext(ctx,AdmitSQL,l.OriginID,u,hash[:],hints.Priority(u),time.Now().UTC()).Scan(&id)
  if errors.Is(e,sql.ErrNoRows){continue};if e!=nil{return 0,e};inserted++
 }
 }
 if len(roots)>0{
 seen,err:=knownLinks(ctx,tx,l.OriginID,roots);if err!=nil{return 0,err}
 fresh:=roots[:0];for _,u:=range roots{if !seen[u]{fresh=append(fresh,u)}}
 n,e:=admitMaps(ctx,tx,l.OriginID,1,sitemap.Roots(l.URL,fresh));if e!=nil{return 0,e};inserted+=n
 }
 if e=tx.Commit();e!=nil{return 0,e};return inserted,nil
}
