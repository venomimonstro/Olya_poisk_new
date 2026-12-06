package ingest

import (
 "context"
 "database/sql"
 "errors"

 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

// OriginApproval verifies explicit operator authorization. Approval is not
// proof of copyright ownership; the operator must review applicable rights
// before setting index_approved. CommitApproved repeats the check under lock.
type OriginApproval struct{DB *sql.DB}
func(p OriginApproval)Approve(ctx context.Context,j Job,_ document.Input)error{
 origin,e:=validate(j);if e!=nil{return e}
 if p.DB==nil{return errors.New("approval source unavailable")}
 var approved bool
 e=p.DB.QueryRowContext(ctx,"SELECT allowed AND index_approved AND origin=$2 AND policy_version=$3 FROM crawl.origins WHERE id=$1",j.OriginID,origin,j.OriginPolicyVersion).Scan(&approved)
 if errors.Is(e,sql.ErrNoRows){return ErrRejected};if e!=nil{return e};if !approved{return ErrRejected};return nil
}
