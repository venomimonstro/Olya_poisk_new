package frontier

import (
 "context"
 "database/sql"
 "encoding/json"

 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
)

// One bounded sample per admission transaction, only when there are new
// eligible links. Per-origin retained cap is already bounded (2000 jobs).
// Never fetch additional pages or read the compressed document body.
func routeHints(ctx context.Context,tx *sql.Tx,id,version int64)(discovery.RouteHints,error){
 rows,e:=tx.QueryContext(ctx,"SELECT d.url,encode(r.content_hash,'hex'),r.profile_version=1,r.quality_flags::integer FROM corpus.documents d JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id WHERE d.origin_id=$1 AND d.allowed AND NOT d.crawl_hidden AND r.policy_version=d.policy_version AND r.origin_policy_version=$2 ORDER BY d.id DESC LIMIT 64",id,version)
 if e!=nil{return nil,e};defer rows.Close()
 var obs []discovery.RouteObservation
 for rows.Next(){var v discovery.RouteObservation;if e=rows.Scan(&v.URL,&v.Hash,&v.Profiled,&v.Flags);e!=nil{return nil,e};obs=append(obs,v)}
 if e=rows.Err();e!=nil{return nil,e}
 rows.Close()
 // Current-policy, recent hard rejects have no published revision, so
 // include a small independent sample without reading HTML or bodies.
 rejected,e:=tx.QueryContext(ctx,`SELECT url FROM crawl.jobs WHERE origin_id=$1 AND policy_version=$2 AND sitemap_depth=0 AND quality_reason<>'' AND quality_rejected_at>=statement_timestamp()-interval '30 days' ORDER BY quality_rejected_at DESC,id DESC LIMIT 16`,id,version)
 if e!=nil{return nil,e};defer rejected.Close()
 for rejected.Next(){var v discovery.RouteObservation;if e=rejected.Scan(&v.URL);e!=nil{return nil,e};v.Rejected=true;obs=append(obs,v)}
 if e=rejected.Err();e!=nil{return nil,e}
 return discovery.LearnRoutes(obs),nil
}
// Exact known URL hashes, including denied documents and retained jobs,
// are removed before consuming the four automatic link-discovery slots.
func knownLinks(ctx context.Context,tx *sql.Tx,id int64,urls []string)(map[string]bool,error){
 known:=map[string]bool{}
 if len(urls)==0{return known,nil}
 if len(urls)>discovery.MaxInput{return nil,ErrLease}
 raw,e:=json.Marshal(urls);if e!=nil||len(raw)>256<<10{return nil,ErrLease}
 rows,e:=tx.QueryContext(ctx,`SELECT u.value FROM jsonb_array_elements_text($2::jsonb) AS u(value)
 WHERE EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=$1 AND j.url_hash=sha256(convert_to(u.value,'UTF8')))
 OR EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=$1 AND d.url_hash=sha256(convert_to(u.value,'UTF8')) AND (NOT d.allowed OR d.url<>u.value))`,id,string(raw))
 if e!=nil{return nil,e};defer rows.Close()
 for rows.Next(){var u string;if e=rows.Scan(&u);e!=nil{return nil,e};known[u]=true}
 return known,rows.Err()
}
