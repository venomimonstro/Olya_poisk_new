package frontier

import (
 "context"
 "database/sql"
 "errors"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/sitemap"
)

// Admit only robots-declared, exact-origin maps after successful completion
// of a non-indexable root. All network requests still require a fresh
// lease, budget and robots evaluation. Never admit from a quality rejection.
func(s Store) DiscoverRootSitemaps(ctx context.Context,l crawlrun.Lease,o crawlrun.Observation,outcome crawlrun.Outcome)(int,error){
 if s.DB==nil||!crawlrun.RootSitemapEligible(l,o,outcome){return 0,ErrLease}
 origin,e:=validTarget(l,crawlrun.Page,l.URL);if e!=nil||l.URL!=origin+"/"{return 0,ErrLease}
 candidates:=sitemap.RootCandidates(l.URL,o.Sitemaps);if len(candidates)==0{return 0,nil}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return 0,e};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL lock_timeout='2s'");e!=nil{return 0,e}
 var locked,allowed bool
 if e=tx.QueryRowContext(ctx,AdmissionLockSQL).Scan(&locked);e!=nil{return 0,e}
 if e=tx.QueryRowContext(ctx,"SELECT allowed AND index_approved AND origin=$2 AND policy_version=$3 FROM crawl.origins WHERE id=$1 FOR UPDATE",l.OriginID,origin,l.PolicyVersion).Scan(&allowed);e!=nil{return 0,e}
 if !allowed{return 0,ErrLease}
 var id int64
 e=tx.QueryRowContext(ctx,`SELECT j.id FROM crawl.jobs j
 WHERE j.id=$1 AND j.origin_id=$2 AND j.generation=$3 AND j.policy_version=$4
 AND j.url=$5 AND j.state='done' AND j.sitemap_depth=0 AND j.robots_permitted
 AND j.page_permitted=$6
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url))
 FOR UPDATE OF j`,l.ID,l.OriginID,l.Generation,l.PolicyVersion,l.URL,outcome!=crawlrun.Denied).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){return 0,ErrLease};if e!=nil{return 0,e}
 known,e:=knownLinks(ctx,tx,l.OriginID,candidates);if e!=nil{return 0,e}
 fresh:=make([]string,0,len(candidates));for _,v:=range candidates{if !known[v]{fresh=append(fresh,v)}}
 n,e:=admitMaps(ctx,tx,l.OriginID,1,sitemap.Roots(l.URL,fresh));if e!=nil{return 0,e}
 if e=tx.Commit();e!=nil{return 0,e};return n,nil
}
