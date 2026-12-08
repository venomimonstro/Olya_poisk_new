// Package ingest commits already policy-approved, extracted documents.
// This API belongs to the trusted data service, not to the crawler network API.
package ingest
import(
 "context"
 "crypto/sha256"
 "database/sql"
 "errors"
 "net/url"
 "net/http"
 "regexp"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
 "github.com/venomimonstro/Olya_poisk_new/internal/siterank"
)
var ErrRejected=errors.New("crawl result no longer admissible")
var uuid=regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
type Job struct{ID,OriginID,Generation,OriginPolicyVersion int64;Token,URL string}
type Receipt struct{DocumentID,RevisionID int64;Reused bool}
type Store struct{DB *sql.DB;Codec contentcodec.Codec;Prediction PredictionOptions}
func validate(j Job)(string,error){
 if j.ID<=0||j.OriginID<=0||j.Generation<=0||j.OriginPolicyVersion<=0||!uuid.MatchString(j.Token){return "",ErrRejected}
 n,e:=registry.Normalize(j.URL);if e!=nil||n!=j.URL{return "",ErrRejected};u,e:=url.Parse(n);if e!=nil{return "",ErrRejected};return u.Scheme+"://"+u.Host,nil
}
// CommitApproved accepts only an explicit trusted eligibility decision. Caller
// must enforce robots, noindex, content rights and parser completeness before
// calling; this method does not handle revocations or redirect aliases.
func(s Store) CommitApproved(ctx context.Context,j Job,in document.Input)(Receipt,error){
 return s.CommitApprovedWithETag(ctx,j,in,"")
}
func(s Store) CommitApprovedWithETag(ctx context.Context,j Job,in document.Input,etag string)(Receipt,error){
 return s.CommitApprovedWithLinks(ctx,j,in,etag,nil)
}

// CommitApprovedWithLinks stores only trusted-extractor observations within the lease transaction.
func(s Store) CommitApprovedWithLinks(ctx context.Context,j Job,in document.Input,etag string,links []string)(Receipt,error){
 return s.CommitProfiled(ctx,j,in,etag,links,nil,nil)
}
func(s Store) CommitProfiled(ctx context.Context,j Job,in document.Input,etag string,links []string,headers http.Header,template []byte)(Receipt,error){
 var out Receipt
 if etag!=""&&!fetch.StrongETag(etag){return out,ErrRejected}
 origin,e:=validate(j);if e!=nil{return out,e}
 if s.DB==nil||s.Codec==nil{return out,errors.New("ingestion unavailable")}
 p,e:=document.Prepare(in);if e!=nil{return out,e}
 frame,e:=s.Codec.Encode([]byte(p.Body));if e!=nil{return out,e}
 decoded,e:=s.Codec.Decode(frame,len(p.Body));if e!=nil||sha256.Sum256(decoded)!=p.ContentHash{return out,errors.New("content frame verification failed")}
 tx,e:=s.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return out,e};defer tx.Rollback()
 // Serialize against policy updates and lease selection before locking the job.
 var actualOrigin string;var allowed bool;var originPolicy int64
 e=tx.QueryRowContext(ctx,"SELECT origin,allowed AND index_approved,policy_version FROM crawl.origins WHERE id=$1 FOR UPDATE",j.OriginID).Scan(&actualOrigin,&allowed,&originPolicy)
 if e!=nil{return out,e};if !allowed||actualOrigin!=origin||originPolicy!=j.OriginPolicyVersion{return out,ErrRejected}
 var jobID int64;var previousSeconds int
 e=tx.QueryRowContext(ctx,`SELECT id,refresh_interval_seconds FROM crawl.jobs WHERE id=$1 AND origin_id=$2 AND generation=$3 AND lease_token=$4::uuid AND url=$5 AND policy_version=$6 AND sitemap_depth=0 AND state='leased' AND robots_permitted AND page_permitted AND lease_until>clock_timestamp() FOR UPDATE`,j.ID,j.OriginID,j.Generation,j.Token,j.URL,j.OriginPolicyVersion).Scan(&jobID,&previousSeconds)
 if errors.Is(e,sql.ErrNoRows){return out,ErrRejected};if e!=nil{return out,e}
 urlHash:=sha256.Sum256([]byte(j.URL))
 if _,e=tx.ExecContext(ctx,`INSERT INTO corpus.documents(origin_id,url,url_hash,allowed) VALUES($1,$2,$3,true) ON CONFLICT(origin_id,url_hash) DO NOTHING`,j.OriginID,j.URL,urlHash[:]);e!=nil{return out,e}
 var actualURL string;var policy int64;var latest sql.NullInt64
 e=tx.QueryRowContext(ctx,`SELECT id,url,allowed,policy_version,latest_revision_id FROM corpus.documents WHERE origin_id=$1 AND url_hash=$2 FOR UPDATE`,j.OriginID,urlHash[:]).Scan(&out.DocumentID,&actualURL,&allowed,&policy,&latest)
 if e!=nil{return out,e};if !allowed||actualURL!=j.URL{return out,ErrRejected}
 if latest.Valid{
  var rev int64
  e=tx.QueryRowContext(ctx,`SELECT id FROM corpus.revisions WHERE id=$1 AND document_id=$2 AND revision_hash=$3 AND policy_version=$4 AND origin_policy_version=$5`,latest.Int64,out.DocumentID,p.RevisionHash[:],policy,originPolicy).Scan(&rev)
  if e==nil{out.RevisionID=rev;out.Reused=true}else if !errors.Is(e,sql.ErrNoRows){return Receipt{},e}
 }
 if !out.Reused{
  if _,e=tx.ExecContext(ctx,`INSERT INTO corpus.contents(hash,codec,raw_size,payload) VALUES($1,'zstd',$2,$3) ON CONFLICT(hash) DO NOTHING`,p.ContentHash[:],len(p.Body),frame);e!=nil{return Receipt{},e}
  // Verify length of the existing deduplicated block; full hash is checked on decode.
  var size int
  if e=tx.QueryRowContext(ctx,"SELECT raw_size FROM corpus.contents WHERE hash=$1",p.ContentHash[:]).Scan(&size);e!=nil{return Receipt{},e};if size!=len(p.Body){return Receipt{},errors.New("content hash collision or corruption")}
  e=tx.QueryRowContext(ctx,`INSERT INTO corpus.revisions(document_id,content_hash,revision_hash,policy_version,origin_policy_version,title,description,snippet,headings,cms,cms_confidence,schema_types,product_key,heading_profile,profile_version,page_kind,script_group,quality_flags,token_count,simhash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,1,$15,$16,$17,$18,$19) RETURNING id`,out.DocumentID,p.ContentHash[:],p.RevisionHash[:],policy,originPolicy,p.Title,p.Description,p.Snippet,p.Headings,p.CMS,p.CMSConfidence,p.SchemaTypes,p.ProductKey(),p.HeadingProfile,p.Profile.Kind,p.Profile.Language,p.Profile.Flags,p.TokenCount,int64(p.SimHash)).Scan(&out.RevisionID);if e!=nil{return Receipt{},e}
  if _,e=tx.ExecContext(ctx,"UPDATE corpus.documents SET latest_revision_id=$1 WHERE id=$2",out.RevisionID,out.DocumentID);e!=nil{return Receipt{},e}
 }
 // Only a trusted fresh, approved HTTP 200 can clear a crawl hide. The
 // previous hidden policy version was fenced by HideSQL; manual bans were
 // checked above and are never cleared here.
 if _,e=tx.ExecContext(ctx,"UPDATE corpus.documents SET crawl_hidden=false,last_checked_at=clock_timestamp() WHERE id=$1",out.DocumentID);e!=nil{return Receipt{},e}
 // An already published revision may be re-enqueued; writer must be idempotent.
 if _,e=tx.ExecContext(ctx,`INSERT INTO corpus.index_outbox(revision_id) SELECT r.id FROM corpus.revisions r JOIN corpus.documents d ON d.id=r.document_id WHERE r.id=$1 AND (r.indexed_at IS NULL OR d.published_revision_id IS DISTINCT FROM r.id) ON CONFLICT(revision_id) DO NOTHING`,out.RevisionID);e!=nil{return Receipt{},e}
 if e=siterank.WriteObservation(ctx,tx,out.DocumentID,out.RevisionID,j.URL,links);e!=nil{return Receipt{},e}
 // Check expiry again after all writes; rollback everything if lease was lost.
 interval:=crawlpolicy.NextSuccessfulRefresh(time.Duration(previousSeconds)*time.Second,latest.Valid,out.Reused)
 interval,e=s.predict(ctx,tx,j,interval,predictionObservation{origin:origin,kind:p.Profile.Kind,prior:latest.Int64,revision:out.RevisionID,policy:policy,changed:latest.Valid&&!out.Reused,header:headers,template:template});if e!=nil{return Receipt{},e}
 e=tx.QueryRowContext(ctx,`UPDATE crawl.jobs SET state='done',attempts=0,due_at=clock_timestamp()+(CASE WHEN $5::text<>'' THEN least($4::bigint,2592000) ELSE $4::bigint END*interval '1 second'),refresh_interval_seconds=$4,lease_token=NULL,lease_until=NULL,etag_v1=$5,etag_revision_id=CASE WHEN $5::text<>'' THEN $6::bigint ELSE NULL END,etag_full_at=CASE WHEN $5::text<>'' THEN clock_timestamp() ELSE NULL END WHERE id=$1 AND generation=$2 AND lease_token=$3::uuid AND state='leased' AND lease_until>clock_timestamp() RETURNING id`,j.ID,j.Generation,j.Token,int64(interval/time.Second),etag,out.RevisionID).Scan(&jobID)
 if errors.Is(e,sql.ErrNoRows){return Receipt{},ErrRejected};if e!=nil{return Receipt{},e}
 if e=tx.Commit();e!=nil{return Receipt{},e};return out,nil
}
