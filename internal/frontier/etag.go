package frontier

import (
 "context"
 "database/sql"
 "errors"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

// LoadETag is a read hint, not a publication or network permission. Only a
// currently visible, latest revision with an age-bounded full fetch qualifies.
// A later origin/document/job change is independently fenced at completion.
func(s Store) LoadETag(ctx context.Context,l crawlrun.Lease)(string,error){
 if s.DB==nil||l.SitemapDepth!=0{return "",ErrLease}
 origin,e:=validTarget(l,crawlrun.Page,l.URL);if e!=nil{return "",e}
 var tag string
 e=s.DB.QueryRowContext(ctx,`SELECT j.etag_v1 FROM crawl.jobs j
 JOIN crawl.origins o ON o.id=j.origin_id
 JOIN corpus.documents d ON d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND d.url=j.url
 JOIN corpus.revisions r ON r.id=j.etag_revision_id AND r.document_id=d.id
 WHERE j.id=$1 AND j.origin_id=$2 AND j.generation=$3 AND j.lease_token=$4::uuid
 AND j.url=$5 AND j.policy_version=$6 AND j.sitemap_depth=0 AND j.state='leased'
 AND j.lease_until>clock_timestamp()+interval '3 seconds'
 AND o.origin=$7 AND o.allowed AND o.index_approved AND o.policy_version=j.policy_version
 AND d.allowed AND NOT d.crawl_hidden AND d.latest_revision_id=r.id AND d.published_revision_id=r.id
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 AND j.etag_full_at>clock_timestamp()-interval '30 days' AND j.etag_full_at<=clock_timestamp()`,l.ID,l.OriginID,l.Generation,l.Token,l.URL,l.PolicyVersion,origin).Scan(&tag)
 if errors.Is(e,sql.ErrNoRows){return "",nil};if e!=nil{return "",e}
 if !fetch.StrongETag(tag){return "",nil};return tag,nil
}
