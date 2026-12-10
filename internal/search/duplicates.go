package search

import (
 "context"
 "database/sql"
 "math/bits"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

type DuplicateSignal struct{
 OriginID int64
 BodyHash,MetadataHash,URLHash,CanonicalHash string
 SimHash int64
 Tokens int
 Kind string
 Schema int
}
func(s DuplicateSignal)valid()bool{
 if s.OriginID<=0||s.Tokens<0||s.Tokens>131072||s.Schema<0||s.Schema & ^document.SchemaMask!=0{return false}
 switch s.Kind{case "unknown","product","article","service","local_business","organization":default:return false}
 return validDigest(s.BodyHash)&&validDigest(s.MetadataHash)&&validDigest(s.URLHash)&&(s.CanonicalHash==""||validDigest(s.CanonicalHash))
}
type DuplicateSource interface{LoadDuplicates(context.Context,[]Revision)(map[Revision]DuplicateSignal,error)}
type PostgresDuplicates struct{DB *sql.DB}
func(e *Engine)SetDuplicateSource(s DuplicateSource){e.duplicates=s}
func(p PostgresDuplicates)LoadDuplicates(ctx context.Context,refs []Revision)(map[Revision]DuplicateSignal,error){
 if p.DB==nil||len(refs)<1||len(refs)>100{return nil,ErrUnavailable}
 ids:=make([]int64,0,len(refs));wanted:=map[Revision]bool{}
 for _,r:=range refs{if r.DocumentID<=0||r.RevisionID<=0||wanted[r]{return nil,ErrUnavailable};wanted[r]=true;ids=append(ids,r.RevisionID)}
 rows,e:=p.DB.QueryContext(ctx,"SELECT document_id,revision_id,origin_id,body_hash,metadata_hash,url_hash,canonical_hash,simhash,token_count,page_kind,schema_types FROM corpus.search_duplicate_signals($1::bigint[])",ids)
 if e!=nil{return nil,e};defer rows.Close()
 out:=map[Revision]DuplicateSignal{}
 for rows.Next(){var ref Revision;var s DuplicateSignal
  if e=rows.Scan(&ref.DocumentID,&ref.RevisionID,&s.OriginID,&s.BodyHash,&s.MetadataHash,&s.URLHash,&s.CanonicalHash,&s.SimHash,&s.Tokens,&s.Kind,&s.Schema);e!=nil{return nil,e}
  if !wanted[ref]||!s.valid(){return nil,ErrUnavailable};if _,ok:=out[ref];ok{return nil,ErrUnavailable};out[ref]=s
 }
 return out,rows.Err()
}
func deduplicateWindow(ctx context.Context,source DuplicateSource,in []scored)[]scored{
 if len(in)<2||len(in)>100{return in}
 deadline,ok:=ctx.Deadline();if !ok||time.Until(deadline)<70*time.Millisecond{return in}
 refs:=make([]Revision,0,len(in));wanted:=map[Revision]bool{}
 for _,v:=range in{r:=Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID};if wanted[r]{return in};wanted[r]=true;refs=append(refs,r)}
 child,stop:=context.WithTimeout(ctx,40*time.Millisecond);defer stop()
 data,e:=source.LoadDuplicates(child,refs)
 if e!=nil||child.Err()!=nil||len(data)>len(in){return in}
 for r,s:=range data{if !wanted[r]||!s.valid(){return in}}
 return collapseDuplicates(in,data)
}
// Protect all structured non-article entities, even mixed schema masks.
// Unknown pages require a verified matching canonical target for suppression.
func comparableDuplicate(s DuplicateSignal)bool{
 return s.valid()&&s.Tokens>=30&&(s.Kind=="article"||s.Kind=="unknown")&&s.Schema & (document.SchemaProduct|document.SchemaService|document.SchemaLocalBusiness|document.SchemaOrganization)==0
}
func sameDuplicateMetadata(a,b DuplicateSignal)bool{
 return comparableDuplicate(a)&&comparableDuplicate(b)&&a.OriginID==b.OriginID&&a.Kind==b.Kind&&a.MetadataHash==b.MetadataHash
}
func pointsTo(a,b DuplicateSignal)bool{
 return a.URLHash!=b.URLHash&&a.CanonicalHash==b.URLHash&&(b.CanonicalHash==""||b.CanonicalHash==b.URLHash)
}
func collapseDuplicates(in []scored,data map[Revision]DuplicateSignal)[]scored{
 if len(in)>100{return in}
 sortScores(in)
 signals:=make([]DuplicateSignal,len(in))
 for i,v:=range in{s:=data[Revision{DocumentID:v.hit.DocumentID,RevisionID:v.hit.RevisionID}];if s.OriginID==v.hit.SiteID&&s.valid(){signals[i]=s}}
 drop:=make([]bool,len(in));representative:=make([]bool,len(in))
 // An exact canonical target must be an independently eligible candidate;
 // metadata and body must both match. Chains and cycles are not followed.
 for i,a:=range signals{
  if !comparableDuplicate(a){continue}
  for j,b:=range signals{
   if i!=j&&sameDuplicateMetadata(a,b)&&a.BodyHash==b.BodyHash&&pointsTo(a,b){drop[i]=true;representative[j]=true;break}
  }
 }
 // Exact article copies without contradictory canonical targets may collapse.
 // Unknown copies without canonical evidence only receive a soft penalty.
 for i,a:=range signals{
  if drop[i]||!comparableDuplicate(a){continue}
  for j:=0;j<i;j++{
   if drop[j]{continue};b:=signals[j]
   if !sameDuplicateMetadata(a,b){continue}
   // Do not collapse independently declared different canonical pages.
   conflict:=a.CanonicalHash!=""&&b.CanonicalHash!=""&&a.CanonicalHash!=b.CanonicalHash
   if conflict{continue}
   if a.BodyHash==b.BodyHash{
    if a.Kind=="article"&&!representative[i]{drop[i]=true}else if !representative[i]{in[i].score*=.82}
    break
   }
   if a.Kind=="article"&&a.Tokens>=80&&b.Tokens>=80&&a.Tokens*100>=b.Tokens*85&&b.Tokens*100>=a.Tokens*85&&bits.OnesCount64(uint64(a.SimHash)^uint64(b.SimHash))<=3{
    in[i].score*=.85;break
   }
  }
 }
 out:=in[:0];for i,v:=range in{if !drop[i]{out=append(out,v)}}
 sortScores(out);return out
}
