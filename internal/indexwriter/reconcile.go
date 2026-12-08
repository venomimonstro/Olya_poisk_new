package indexwriter

import (
 "context"
 "encoding/hex"
 "errors"
)

// ReconcileCandidate represents one authoritative revision. Only the current
// published revision or a strictly superseded nonpublished revision qualifies.
type ReconcileCandidate struct {
 RevisionID, DocumentID int64
 Digest string
 Published bool
}

type ReconcileSource interface {
 ReconcileCandidates(context.Context,int64,int)([]ReconcileCandidate,error)
 // ReloadPublished must recheck eligibility and return the exact revision.
 ReloadPublished(context.Context,ReconcileCandidate)(Record,error)
 // Obsolete must recheck that the revision is neither latest nor published.
 Obsolete(context.Context,ReconcileCandidate)(bool,error)
}

type ReconcileIndex interface {
 Inspect(context.Context,int64)(IndexState,error)
 WriteVerified(context.Context,Record)error
 DeleteVerified(context.Context,int64)error
}

type IndexState struct {
 Found bool
 DocumentID int64
 Digest string
 Active int
}

type ReconcileResult struct {
 LastRevision int64 `json:"last_revision"`
 Checked int `json:"checked"`
 PublishedChecked int `json:"published_checked"`
 PublishedMatched int `json:"published_matched"`
 ObsoleteChecked int `json:"obsolete_checked"`
 Missing int `json:"missing"`
 Mismatched int `json:"mismatched"`
 ObsoletePresent int `json:"obsolete_present"`
 Repaired int `json:"repaired"`
 Removed int `json:"removed"`
 Changed int `json:"changed"`
}

var ErrReconcileChanged=errors.New("authoritative revision changed")

// ReconcilePage advances its cursor only after a candidate was completely
// processed. On error the partial result is safe to resume. Mutating mode
// requires a maintenance window with all other index writers stopped.
// It never writes authoritative publication state or PostgreSQL content.
func ReconcilePage(ctx context.Context,s ReconcileSource,i ReconcileIndex,after int64,limit int,apply bool)(ReconcileResult,error){
 out:=ReconcileResult{LastRevision:after}
 if s==nil||i==nil||after<0||limit<1||limit>50{return out,errors.New("invalid reconciliation configuration")}
 rows,e:=s.ReconcileCandidates(ctx,after,limit);if e!=nil{return out,e}
 if len(rows)>limit{return out,errors.New("oversized reconciliation page")}
 // Validate the complete page before allowing any mutation.
 last:=after
 for _,r:=range rows{
  digest,err:=hex.DecodeString(r.Digest)
  if r.RevisionID<=last||r.DocumentID<=0||err!=nil||len(digest)!=32||hex.EncodeToString(digest)!=r.Digest{return out,errors.New("invalid reconciliation candidate")}
  last=r.RevisionID
 }
 for _,r:=range rows{
  if e=ctx.Err();e!=nil{return out,e}
  state,e:=i.Inspect(ctx,r.RevisionID);if e!=nil{return out,e}
  if r.Published{
   missing:=!state.Found
   mismatch:=state.Found&&(state.DocumentID!=r.DocumentID||state.Digest!=r.Digest||state.Active!=1)
   if apply&&(missing||mismatch){
    record,err:=s.ReloadPublished(ctx,r)
    if errors.Is(err,ErrReconcileChanged){out.Changed++}else if err!=nil{return out,err}else{
     if record.RevisionID!=r.RevisionID||record.DocumentID!=r.DocumentID||record.Digest!=r.Digest{return out,errors.New("reconciliation record mismatch")}
     if e=i.WriteVerified(ctx,record);e!=nil{return out,e};out.Repaired++
    }
   }
   // Count only fully processed candidates. Match means before any repair.
   out.PublishedChecked++
   if missing{out.Missing++}else if mismatch{out.Mismatched++}else{out.PublishedMatched++}
  }else{
   if state.Found{
    if apply{
     ok,err:=s.Obsolete(ctx,r);if err!=nil{return out,err}
     if !ok{out.Changed++}else{if e=i.DeleteVerified(ctx,r.RevisionID);e!=nil{return out,e};out.Removed++}
    }
    out.ObsoletePresent++
   }
   out.ObsoleteChecked++
  }
  out.Checked++;out.LastRevision=r.RevisionID
 }
 return out,nil
}
